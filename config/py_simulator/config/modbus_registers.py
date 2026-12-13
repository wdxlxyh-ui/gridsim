
REGISTERS = {
    "Meter": {
        "base_addr": 0,
        "points": {
            "ActivePower": 0
        },
        "descriptions": {
            "ActivePower": "Active Power (calculated)"
        }
    },
    "BESS": {
        "base_addr": 0,
        "points": {
            "BS.ActivePW": 0,
            "BS.Soc": 2,
            "BS.MaxChargePower": 4,
            "BS.MaxDischargePower": 6,
            "BS.EndChargeSOC": 8,
            "BS.EndDischargeSOC": 10,
            "BS.Soh": 12,
            "BS.SysAPSetPoint": 14,
            "BS.OemState": 16,
            "BS.CtrlState": 18,
            "BS.TotalChargingEng": 20,
            "BS.TotalDischargingEng": 22
        },
        "descriptions": {
            "BS.ActivePW": "Battery Active Power",
            "BS.Soc": "State of Charge",
            "BS.MaxChargePower": "Max Charge Power",
            "BS.MaxDischargePower": "Max Discharge Power",
            "BS.EndChargeSOC": "End Charge SOC",
            "BS.EndDischargeSOC": "End Discharge SOC",
            "BS.Soh": "State of Health",
            "BS.SysAPSetPoint": "System Active Power Setpoint",
            "BS.OemState": "OEM State",
            "BS.CtrlState": "Control State",
            "BS.TotalChargingEng": "Total Charging Energy",
            "BS.TotalDischargingEng": "Total Discharging Energy"
        }
    },
    "PV": {
        "base_addr": 0,
        "points": {
            "INV.GenActivePW": 0,
            "INV.APProductionKWH": 2,
            "INV.LimitPower": 4,
            "INV.OemState": 6,
            "INV.CtrlState": 8,
            "INV.Start": 10,
            "INV.Stop": 12,
            "INV.State": 14,
            "INV.APProduction": 16
        },
        "descriptions": {
            "INV.GenActivePW": "Generated Active Power",
            "INV.APProductionKWH": "Active Power Production KWH",
            "INV.LimitPower": "Limit Power",
            "INV.OemState": "OEM State",
            "INV.CtrlState": "Control State",
            "INV.Start": "Start",
            "INV.Stop": "Stop",
            "INV.State": "State",
            "INV.APProduction": "Active Power Production"
        }
    },
    "EV": {
        "base_addr": 0,
        "points": {
            "PUB_CONN.ChargePW": 0,
            "PUB_CONN.CurrentL1": 2,
            "PUB_CONN.CurrentL2": 4,
            "PUB_CONN.CurrentL3": 6,
            "PUB_CONN.ChargePWSet": 8,
            "PUB_CONN.ChargeCurSetL1": 10,
            "PUB_CONN.OemState": 12,
            "PUB_CONN.ChargeEnergyKWH": 14,
            "PUB_CONN.CtrlState": 16,
            "PUB_CONN.State": 18,
            "PUB_CONN.PhaseMode": 20  # New: 0=Single Phase, 1=Three Phase
        },
        "descriptions": {
            "PUB_CONN.ChargePW": "Charge Power",
            "PUB_CONN.CurrentL1": "Current L1",
            "PUB_CONN.CurrentL2": "Current L2",
            "PUB_CONN.CurrentL3": "Current L3",
            "PUB_CONN.ChargePWSet": "Charge Power Setpoint",
            "PUB_CONN.ChargeCurSetL1": "Charge Current Set L1",
            "PUB_CONN.OemState": "OEM State",
            "PUB_CONN.ChargeEnergyKWH": "Charge Energy KWH",
            "PUB_CONN.CtrlState": "Control State",
            "PUB_CONN.State": "State",
            "PUB_CONN.PhaseMode": "Phase Mode (0=Single Phase, 1=Three Phase)"
        }
    },
    "Load": {
        "base_addr": 0,
        "points": {
            "Load.Power": 0
        },
        "descriptions": {
            "Load.Power": "Load Power"
        }
    },
    "Wind": {
        "base_addr": 0,
        "points": {
            "WT.CtrlEnabled": 0,
            "WT.TheoryPW": 2,
            "WT.GenActivePW": 4,
            "WT.TargetPW": 6
        },
        "descriptions": {
            "WT.CtrlEnabled": "Controllable State",
            "WT.TheoryPW": "Theoretical Available Power kW",
            "WT.GenActivePW": "Real-time Power kW",
            "WT.TargetPW": "Target Power kW"
        }
    }
}