"""
TSDB 回放引擎

提供从 EnOS TSDB 拉取数据并写入模拟器测点的能力。
与 Go 策略共享 config/enos/projects.json 配置。
"""
import os
import json
import time
import threading
import logging
from typing import Dict, List, Optional, Any, Callable
from datetime import datetime, timedelta

logger = logging.getLogger(__name__)

# 默认配置目录（相对于 GridSim 配置目录）
DEFAULT_ENOS_CONFIG_DIR = "enos"
DEFAULT_PROJECTS_FILE = "projects.json"


class EnOSConfig:
    """EnOS 配置管理，复用 Go 策略的配置文件"""
    
    def __init__(self, config_dir: str):
        """
        初始化 EnOS 配置
        
        Args:
            config_dir: GridSim 配置目录（包含 enos/projects.json）
        """
        self.config_dir = config_dir
        self.projects: List[Dict] = []
        self.project_by_id: Dict[str, Dict] = {}
        self._load_projects()
    
    def _load_projects(self):
        """加载 EnOS 项目配置（与 Go 策略共享）"""
        projects_path = os.path.join(self.config_dir, DEFAULT_ENOS_CONFIG_DIR, DEFAULT_PROJECTS_FILE)
        
        if not os.path.exists(projects_path):
            logger.warning(f"EnOS 配置文件不存在: {projects_path}")
            return
        
        try:
            with open(projects_path, 'r', encoding='utf-8') as f:
                self.projects = json.load(f)
            
            # 建立索引
            for p in self.projects:
                self.project_by_id[p.get('id', '')] = p
            
            logger.info(f"加载了 {len(self.projects)} 个 EnOS 项目配置")
        except Exception as e:
            logger.error(f"加载 EnOS 配置失败: {e}")
    
    def get_project(self, project_id: str) -> Optional[Dict]:
        """获取指定项目的配置"""
        return self.project_by_id.get(project_id)
    
    def get_connection(self, project_id: str) -> Optional[Dict]:
        """获取指定项目的连接信息"""
        project = self.get_project(project_id)
        if project:
            return project.get('connection', {})
        return None
    
    def get_point(self, project_id: str, point_ref: str) -> Optional[Dict]:
        """获取指定测点的配置"""
        project = self.get_project(project_id)
        if not project:
            return None
        
        for pt in project.get('points', []):
            if pt.get('ref') == point_ref:
                return pt
        return None
    
    def find_point_by_asset_point(self, asset_id: str, point_id: str) -> Optional[tuple]:
        """通过资产 ID 和测点 ID 查找项目和测点引用
        
        Returns:
            (project_id, point_ref) 或 None
        """
        for project in self.projects:
            for pt in project.get('points', []):
                if pt.get('asset_id') == asset_id and pt.get('point_id') == point_id:
                    return (project.get('id'), pt.get('ref'))
        return None


class ReplayProvider:
    """EnOS TSDB 回放引擎"""
    
    def __init__(self, config_dir: str, point_writer: Callable[[str, float], None]):
        """
        初始化回放引擎
        
        Args:
            config_dir: GridSim 配置目录
            point_writer: 测点写入回调函数 (point_ref, value) -> None
        """
        self.config_dir = config_dir
        self.point_writer = point_writer
        self.running = False
        self.thread = None
        self.enos_config = EnOSConfig(config_dir)
        self.subscriptions: List[Dict] = []  # [{project_id, point_ref, output_mode, target_point, interval_sec}]
        self._load_subscriptions()
    
    def _load_subscriptions(self):
        """加载回放订阅配置"""
        replay_path = os.path.join(self.config_dir, 'replay_config.json')
        if os.path.exists(replay_path):
            try:
                with open(replay_path, 'r', encoding='utf-8') as f:
                    config = json.load(f)
                self.subscriptions = config.get('subscriptions', [])
                logger.info(f"加载了 {len(self.subscriptions)} 个回放订阅")
            except Exception as e:
                logger.error(f"加载回放配置失败: {e}")
    
    def start(self):
        """启动回放引擎"""
        if self.running:
            return
        
        if not self.subscriptions:
            logger.info("没有回放订阅，跳过启动")
            return
        
        self.running = True
        self.thread = threading.Thread(target=self._run_loop, daemon=True)
        self.thread.start()
        logger.info("回放引擎已启动")
    
    def stop(self):
        """停止回放引擎"""
        self.running = False
        if self.thread:
            self.thread.join(timeout=5)
        logger.info("回放引擎已停止")
    
    def _run_loop(self):
        """主循环"""
        while self.running:
            try:
                self._fetch_and_write()
            except Exception as e:
                logger.error(f"回放错误: {e}")
            
            # 默认每秒检查一次
            time.sleep(1)
    
    def _fetch_and_write(self):
        """从 EnOS 获取数据并写入测点"""
        for sub in self.subscriptions:
            self._process_subscription(sub)
    
    def _process_subscription(self, sub: Dict):
        """处理单个订阅"""
        project_id = sub.get('project_id')
        point_ref = sub.get('point_ref')
        output_mode = sub.get('output_mode', 'direct')
        target_point = sub.get('target_point')  # 用于取小/取大
        
        if not project_id or not point_ref:
            return
        
        # 获取 EnOS 数据
        value = self._fetch_enos_value(project_id, point_ref)
        if value is None:
            return
        
        # 根据输出模式处理
        if output_mode == 'min_with_target' and target_point:
            target_value = self._get_current_value(target_point)
            if target_value is not None:
                value = min(value, target_value)
        elif output_mode == 'max_with_target' and target_point:
            target_value = self._get_current_value(target_point)
            if target_value is not None:
                value = max(value, target_value)
        
        # 写入测点
        self.point_writer(point_ref, value)
    
    def _fetch_enos_value(self, project_id: str, point_ref: str) -> Optional[float]:
        """从 EnOS 获取测点值
        
        TODO: 实现 EnOS API 调用
        当前返回 None，等待后续实现
        """
        # 获取项目和测点配置
        project = self.enos_config.get_project(project_id)
        point = self.enos_config.get_point(project_id, point_ref)
        
        if not project or not point:
            logger.warning(f"找不到 EnOS 配置: project={project_id}, point={point_ref}")
            return None
        
        # TODO: 调用 EnOS API 获取数据
        # connection = project.get('connection', {})
        # asset_id = point.get('asset_id')
        # point_id = point.get('point_id')
        
        return None
    
    def _get_current_value(self, point_ref: str) -> Optional[float]:
        """获取当前测点值（用于取小/取大计算）
        
        TODO: 实现从模拟器获取当前值
        """
        return None


def create_provider(config_dir: str, point_writer: Callable[[str, float], None]) -> Optional[ReplayProvider]:
    """创建回放引擎实例"""
    return ReplayProvider(config_dir, point_writer)
