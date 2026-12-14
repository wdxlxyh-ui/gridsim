"""
Wind turbine model for Python microgrid simulator.
Supports CSV replay, random fluctuation, and EnOS realtime data modes.
"""
import os
import json
import logging
import random
import math
from datetime import datetime
from typing import Dict, Optional, Any

logger = logging.getLogger(__name__)


class WindModel:
    """
    Wind turbine model with 4 default points:
    - CtrlEnabled (DI): Controllable state
    - TheoryPW (AI): Available power (theoretical)
    - GenActivePW (AI): Real-time power
    - TargetPW (AO): Target power setpoint
    """
    
    # Point definitions (matching Go point_mapper.go)
    POINTS = [
        {"name": "CtrlEnabled", "offset": 0, "type": "DI", "desc": "可控状态"},
        {"name": "TheoryPW", "offset": 2, "type": "AI", "desc": "可用功率 kW"},
        {"name": "GenActivePW", "offset": 4, "type": "AI", "desc": "实时功率 kW"},
        {"name": "TargetPW", "offset": 6, "type": "AO", "desc": "目标功率 kW"},
    ]
    
    def __init__(self, config: Dict[str, Any], start_time: str = "08:00", 
                 enos_feed_url: Optional[str] = None):
        self.device_key = config.get("DeviceKey", "WT_01")
        self.rated_power = config.get("ratedPower", 2000)  # kW
        self.slave_id = config.get("slave_id", 10)
        
        # Data mode: 0=CSV, 1=random, 2=EnOS realtime
        self.mode = config.get("mode", 1)
        self.csv_file = config.get("csv_file", "")
        
        # EnOS configuration (mode=2)
        self.enos_project_id = config.get("enos_project_id", "")
        self.enos_point_id = config.get("enos_point_id", "")
        self.enos_output_mode = config.get("enos_output_mode", "direct")
        self.enos_target_ioa = config.get("enos_target_ioa", 0)
        self.enos_init_value = config.get("enos_init_value", 0)
        
        # Line loss (percentage, e.g., 2 = 2% loss)
        # Applied to output power: reported_power = gen_power * (1 - line_loss)
        loss = config.get('lineLoss', 0)
        self.line_loss = loss / 100.0 if loss > 0.01 else loss  # Support both 2 and 0.02
        
        # EnOS feed URL for fetching realtime data
        self.enos_feed_url = enos_feed_url
        
        # Parse start time
        self.start_hour = 8
        self.start_minute = 0
        if start_time:
            parts = start_time.split(":")
            if len(parts) >= 2:
                self.start_hour = int(parts[0])
                self.start_minute = int(parts[1])
        
        # Power curve for CSV mode
        self.power_curve: Dict[float, float] = {}
        
        # Current values
        self.ctrl_enabled = True
        self.theory_power = 0.0
        self.gen_power = 0.0
        self.target_power = 0.0
        
        # Load CSV if mode=0
        if self.mode == 0 and self.csv_file:
            self._load_csv()
        elif self.mode == 0:
            logger.warning(f"WindModel {self.device_key}: mode=0 but no csv_file, falling back to mode=1")
            self.mode = 1
        
        logger.info(f"WindModel initialized for {self.device_key}: "
                   f"ratedPower={self.rated_power} kW, mode={self.mode}, "
                   f"slave_id={self.slave_id}, lineLoss={self.line_loss*100:.1f}%")
    
    
    def _load_csv(self):
        """Load power curve from CSV file."""
        csv_path = os.path.join("config", self.csv_file)
        if not os.path.exists(csv_path):
            raise FileNotFoundError(f"CSV file {csv_path} not found")
        
        with open(csv_path, 'r') as f:
            lines = f.readlines()
        
        for line in lines[1:]:  # Skip header
            line = line.strip()
            if not line:
                continue
            parts = line.split(',')
            if len(parts) >= 2:
                try:
                    hour = float(parts[0])
                    power = float(parts[1])
                    self.power_curve[hour] = power
                except (ValueError, IndexError):
                    continue
        
        if not self.power_curve:
            raise ValueError(f"No valid data loaded from {csv_path}")
        
        logger.info(f"Loaded wind power curve from {csv_path}: {len(self.power_curve)} points")
    
    def update(self, sim_time: float) -> Dict[str, Any]:
        """
        Update model state and return point values.
        
        Args:
            sim_time: Simulation time in seconds from start
            
        Returns:
            Dict with point values: {reg_name: value}
        """
        sim_hours = sim_time / 3600.0
        current_hour = (self.start_hour + sim_hours) % 24
        
        if self.mode == 0:
            # CSV curve replay
            self.gen_power = self._interpolate_power(current_hour)
            self.theory_power = self.gen_power * (1.0 + random.uniform(-0.05, 0.05))
        elif self.mode == 1:
            # Random fluctuation with daily pattern
            self._update_random(current_hour)
        elif self.mode == 2:
            # EnOS realtime data
            self._update_enos()
        else:
            self.gen_power = 0.0
            self.theory_power = 0.0
        
        # CtrlEnabled is always True when generating power
        self.ctrl_enabled = self.gen_power > 0 or self.theory_power > 0
        
        # Apply line loss: reported power = gen_power * (1 - line_loss)
        reported_power = self.gen_power * (1 - self.line_loss)
        
        return {
            "WT.CtrlEnabled": 1 if self.ctrl_enabled else 0,
            "WT.TheoryPW": self.theory_power,
            "WT.GenActivePW": reported_power,
            "WT.TargetPW": self.target_power,
        }
    
    def _interpolate_power(self, hour: float) -> float:
        """Interpolate power from CSV curve."""
        if not self.power_curve:
            return 0.0
        
        hours = sorted(self.power_curve.keys())
        if hour < hours[0]:
            return self.power_curve[hours[0]]
        if hour > hours[-1]:
            return self.power_curve[hours[-1]]
        
        for i in range(len(hours) - 1):
            if hours[i] <= hour <= hours[i+1]:
                t = (hour - hours[i]) / (hours[i+1] - hours[i])
                return self.power_curve[hours[i]] * (1-t) + self.power_curve[hours[i+1]] * t
        
        return 0.0
    
    def _update_random(self, hour: float):
        """Generate random wind power with daily pattern."""
        # Wind power typically peaks during midday and night
        # Simple sinusoidal pattern with noise
        base_factor = 0.3 + 0.4 * math.sin(2 * math.pi * hour / 24)
        noise = random.uniform(-0.1, 0.1)
        
        self.theory_power = self.rated_power * max(0, min(1, base_factor + noise))
        self.gen_power = self.theory_power * (0.9 + random.uniform(0, 0.1))
    
    def _update_enos(self):
        """Fetch and apply EnOS realtime data via GridSim API."""
        if not self.enos_project_id or not self.enos_point_ref:
            # Use init value if EnOS config is incomplete
            self.gen_power = self.enos_init_value
            self.theory_power = self.enos_init_value
            return
        
        try:
            import requests
            # Use GridSim EnOS API (default: localhost:8989)
            base_url = os.environ.get("GRIDSIM_API_URL", "http://localhost:8989")
            url = f"{base_url}/api/v1/enos/value"
            params = {
                "project_id": self.enos_project_id,
                "point_id": self.enos_point_ref,
            }
            resp = requests.get(url, params=params, timeout=5)
            if resp.status_code == 200:
                data = resp.json()
                if data.get("ok"):
                    enos_value = data.get("value", self.enos_init_value)
                    
                    # Apply output mode
                    if self.enos_output_mode == "direct":
                        self.gen_power = enos_value
                    elif self.enos_output_mode == "min_with_target":
                        self.gen_power = min(enos_value, self.target_power)
                    elif self.enos_output_mode == "max_with_target":
                        self.gen_power = max(enos_value, self.target_power)
                    else:
                        self.gen_power = enos_value
                    
                    # Theory power is slightly higher (5% margin for curtailment)
                    self.theory_power = enos_value * (1.0 + random.uniform(-0.02, 0.02))
                    logger.debug(f"WindModel {self.device_key}: EnOS value={enos_value:.1f} kW")
                    return
                else:
                    logger.warning(f"WindModel {self.device_key}: EnOS data not available: {data.get('error')}")
            else:
                logger.warning(f"WindModel {self.device_key}: EnOS API returned {resp.status_code}")
        except Exception as e:
            logger.warning(f"WindModel {self.device_key}: EnOS fetch failed: {e}")
        
        # Fallback to init value
        self.gen_power = self.enos_init_value
        self.theory_power = self.enos_init_value

    def set_point(self, reg_name: str, value: float):
        """Handle setpoint commands (AO writes)."""
        if reg_name == "WT.TargetPW":
            self.target_power = value
            logger.info(f"WindModel {self.device_key}: TargetPW set to {value} kW")
