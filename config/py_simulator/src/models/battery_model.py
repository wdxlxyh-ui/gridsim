import logging
logger = logging.getLogger('state')

class BatteryModel:
    def __init__(self, config, start_hour, devices_data=None, device_key=None, data_lock=None):
        self.config = config
        self.devices_data = devices_data
        self.device_key = device_key
        self.data_lock = data_lock
        self.rated_capacity = config.get('ratedCapacity', 200)
        self.max_charge_power = config.get('maxChargePower', 100)
        self.max_discharge_power = config.get('maxDischargePower', 100)
        self.soc_max = config.get('socMax', 0.9)
        self.soc_min = config.get('socMin', 0.1)
        self.initial_soc = config.get('initial_soc', 0.5)
        self.voltage_nominal = config.get('voltage_nominal', 48)
        self.resistance = config.get('resistance', 0.01)
        
        # Charge/discharge efficiency (percentage, e.g., 95 = 95% efficiency)
        # Charging efficiency: how much energy actually stored vs input
        eff = config.get('chargeEfficiency', 95)
        self.charge_efficiency = eff / 100.0 if eff > 1 else eff  # Support both 95 and 0.95
        # Discharging efficiency: how much energy actually output vs stored
        eff = config.get('dischargeEfficiency', 95)
        self.discharge_efficiency = eff / 100.0 if eff > 1 else eff
        
        # Line loss (percentage, e.g., 2 = 2% loss)
        # Applied to output power: actual_output = output * (1 - line_loss)
        loss = config.get('lineLoss', 0)
        self.line_loss = loss / 100.0 if loss > 0.01 else loss  # Support both 2 and 0.02
        
        self.soc = min(self.soc_max * 100.0, max(self.soc_min * 100.0, self.initial_soc * 100.0))
        self.active_power = 0.0
        self.total_charging_eng = 0.0
        self.total_discharging_eng = 0.0
        self.total_charging_input = 0.0  # Total input energy (before efficiency loss)
        self.total_discharging_output = 0.0  # Total output energy (after efficiency loss)
        self.start_hour = start_hour
        
        if self.devices_data and self.device_key and self.data_lock:
            with self.data_lock:
                self.devices_data[self.device_key]['data'][2] = self.soc
                
        logger.info(f"BatteryModel initialized for {config.get('DeviceKey')}: "
                   f"ratedCapacity = {self.rated_capacity} kWh, "
                   f"Start hour = {self.start_hour}, "
                   f"Initial SOC = {self.soc:.1f}%, "
                   f"SOC range = [{self.soc_min * 100.0:.1f}, {self.soc_max * 100.0:.1f}]%, "
                   f"Efficiency = charge {self.charge_efficiency*100:.1f}%, discharge {self.discharge_efficiency*100:.1f}%")

    def update(self, p_command=0.0):
        try:
            if self.devices_data and self.device_key and self.data_lock:
                with self.data_lock:
                    soc_raw = self.devices_data[self.device_key]['data'].get(2, None)
                    if soc_raw is not None:
                        new_soc = max(self.soc_min * 100.0, min(self.soc_max * 100.0, soc_raw))
                        if abs(new_soc - self.soc) > 0.1:
                            self.soc = new_soc
                            logger.info(f"BatteryModel: SOC directly set to {self.soc:.1f}%")

            p_command = max(-self.max_discharge_power, min(self.max_charge_power, p_command))
            self.active_power = p_command
            
            # Line loss affects the reported power (what the meter sees)
            # For discharging: meter sees less than battery output
            # For charging: meter sees more than battery input (need more from grid to charge)
            # The reported BS.ActivePower includes line loss
            reported_power = self.active_power
            if self.active_power > 0:  # Charging
                # Meter sees more power being drawn from grid
                reported_power = self.active_power / (1 - self.line_loss) if self.line_loss < 1 else self.active_power
            elif self.active_power < 0:  # Discharging
                # Meter sees less power being delivered to load
                reported_power = self.active_power * (1 - self.line_loss)
            
            time_step = 1.0 / 3600.0
            energy_increment = self.active_power * time_step  # Energy at battery terminal
            
            # Apply efficiency
            # Charging: input energy * efficiency = stored energy
            # Discharging: stored energy * efficiency = output energy
            if energy_increment > 0:  # Charging
                # Input energy -> stored energy (with charging loss)
                stored_energy = energy_increment * self.charge_efficiency
                soc_increment = (stored_energy / self.rated_capacity) * 100.0
            else:  # Discharging
                # Stored energy -> output energy (with discharging loss)
                # To get the same output, we need to discharge more from the battery
                output_energy = -energy_increment  # Positive value
                discharged_energy = output_energy / self.discharge_efficiency
                soc_increment = -(discharged_energy / self.rated_capacity) * 100.0
            
            new_soc = self.soc + soc_increment

            if self.active_power > 0:
                if new_soc > self.soc_max * 100.0:
                    excess_soc = new_soc - self.soc_max * 100.0
                    excess_energy = (excess_soc / 100.0) * self.rated_capacity
                    stored_energy -= excess_energy
                    soc_increment = (stored_energy / self.rated_capacity) * 100.0
                    new_soc = self.soc_max * 100.0
                self.total_charging_eng += stored_energy
                self.total_charging_input += energy_increment  # Track input before efficiency
                self.soc = min(self.soc_max * 100.0, self.soc + soc_increment)
            elif self.active_power < 0:
                if new_soc < self.soc_min * 100.0:
                    excess_soc = self.soc_min * 100.0 - new_soc
                    excess_energy = (excess_soc / 100.0) * self.rated_capacity
                    discharged_energy -= excess_energy
                    soc_increment = -(discharged_energy / self.rated_capacity) * 100.0
                    new_soc = self.soc_min * 100.0
                # Track output after efficiency
                output_energy = abs(energy_increment) * self.discharge_efficiency
                self.total_discharging_eng += output_energy
                self.total_discharging_output += output_energy
                self.soc = max(self.soc_min * 100.0, self.soc + soc_increment)
            else:
                soc_increment = 0.0

            self.soc = min(self.soc_max * 100.0, max(self.soc_min * 100.0, self.soc))

            if self.devices_data and self.device_key and self.data_lock:
                with self.data_lock:
                    self.devices_data[self.device_key]['data'][2] = self.soc

            logger.debug(f"BatteryModel update: ActivePW = {self.active_power} kW (reported: {reported_power:.2f} kW with line loss {self.line_loss*100:.1f}%), "
                        f"Energy increment = {energy_increment:.6f} kWh, "
                        f"TotalChargingEng = {self.total_charging_eng:.2f} kWh, "
                        f"TotalDischargingEng = {self.total_discharging_eng:.2f} kWh, "
                        f"SOC = {self.soc:.1f}%")

            return {
                'BS.ActivePW': reported_power,  # Power with line loss (what meter sees)
                'BS.Soc': self.soc,
                'BS.MaxChargePower': self.max_charge_power,
                'BS.MaxDischargePower': self.max_discharge_power,
                'BS.EndChargeSOC': self.soc_max * 100.0,
                'BS.EndDischargeSOC': self.soc_min * 100.0,
                'BS.Soh': 100.0,
                'BS.SysAPSetPoint': p_command,
                'BS.OemState': 1,
                'BS.CtrlState': 1,
                'BS.TotalChargingEng': self.total_charging_eng,
                'BS.TotalDischargingEng': self.total_discharging_eng
            }
        except Exception as e:
            logger.error(f"Error in BatteryModel update for {self.config.get('DeviceKey')}: {str(e)}")
            self.active_power = 0.0
            return {
                'BS.ActivePW': 0.0,
                'BS.Soc': self.soc,
                'BS.MaxChargePower': self.max_charge_power,
                'BS.MaxDischargePower': self.max_discharge_power,
                'BS.EndChargeSOC': self.soc_max * 100.0,
                'BS.EndDischargeSOC': self.soc_min * 100.0,
                'BS.Soh': 100.0,
                'BS.SysAPSetPoint': p_command,
                'BS.OemState': 1,
                'BS.CtrlState': 1,
                'BS.TotalChargingEng': self.total_charging_eng,
                'BS.TotalDischargingEng': self.total_discharging_eng
            }