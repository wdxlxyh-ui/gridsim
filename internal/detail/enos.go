package detail

import (
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gridsim/internal/model"
	"gridsim/pkg/enos"
)

// GlobalEnOSSource gives strategies access to EnOS data. It is set at startup and is nil
// when the EnOS feature is not available.
var GlobalEnOSSource enos.Source

// enosNow returns the wall clock. Tests replace it.
var enosNow = time.Now

const (
	enosModeRealtime = "realtime"
	enosModeHistory  = "history"

	enosDefaultPeriodMs = 1000
	enosDefaultBuffer   = enos.DefaultBufferMinutes
	enosMaxRangeDays    = 366
)

// enosRunState is the per-run state of an EnOS strategy. It is reset whenever the strategy starts.
type enosRunState struct {
	started     bool
	owner       string    // history: identifies this run's feed
	clockMs     int64     // history: replay clock, in ms
	lastTick    time.Time // history: previous tick, for elapsed time
	finished    bool      // history: the clock reached the end of the range
	initApplied bool      // the initial value was written
	lastWritten float64
	written     bool
	lastErr     string
}

// NormalizeEnOSParams checks the EnOS parameters of a strategy and fills defaults. It returns an
// error that the user can read. It is called before a strategy is saved.
func NormalizeEnOSParams(p *model.StrategyParams) error {
	switch p.EnOSMode {
	case "":
		p.EnOSMode = enosModeRealtime
	case enosModeRealtime, enosModeHistory:
	default:
		return fmt.Errorf("EnOS 回放模式无效：%q，只能是 realtime 或 history", p.EnOSMode)
	}

	legacy := p.EnOSAssetID != "" || p.EnOSPointID != ""
	switch {
	case p.EnOSProjectID != "":
		if p.EnOSPointRef == "" {
			return fmt.Errorf("请选择 EnOS 测点")
		}
	case legacy:
		if p.EnOSAssetID == "" || p.EnOSPointID == "" {
			return fmt.Errorf("旧版 EnOS 参数需要同时填写资产 ID 和测点 ID")
		}
	default:
		return fmt.Errorf("请选择 EnOS 项目和测点")
	}

	// 输出模式校验
	switch p.EnOSOutputMode {
	case "", "direct":
		p.EnOSOutputMode = "direct"
	case "min_with_target", "max_with_target":
		if p.EnOSTargetIOA == 0 {
			return fmt.Errorf("输出模式 %q 需要指定目标测点", p.EnOSOutputMode)
		}
	default:
		return fmt.Errorf("输出模式无效：%q，只能是 direct、min_with_target 或 max_with_target", p.EnOSOutputMode)
	}

	// EnOS data is second-level, so EnOS strategies default to a 1 s tick.
	if p.PeriodMs == 0 {
		p.PeriodMs = enosDefaultPeriodMs
	}

	if p.EnOSReplaySpeed == 0 {
		p.EnOSReplaySpeed = 1
	}
	if p.EnOSReplaySpeed < 0.1 || p.EnOSReplaySpeed > 10 {
		return fmt.Errorf("回放倍速必须在 0.1 到 10 之间")
	}

	if p.EnOSMode == enosModeHistory {
		start, err := parseEnOSTime(p.EnOSStartTime)
		if err != nil {
			return fmt.Errorf("回放开始时间无效：%v", err)
		}
		end, err := parseEnOSTime(p.EnOSEndTime)
		if err != nil {
			return fmt.Errorf("回放结束时间无效：%v", err)
		}
		if !end.After(start) {
			return fmt.Errorf("回放结束时间必须晚于开始时间")
		}
		if end.Sub(start) > enosMaxRangeDays*24*time.Hour {
			return fmt.Errorf("单次历史回放不能超过 %d 天", enosMaxRangeDays)
		}
		if p.EnOSBufferMinutes == 0 {
			p.EnOSBufferMinutes = enosDefaultBuffer
		}
		if p.EnOSBufferMinutes < 1 || p.EnOSBufferMinutes > 1440 {
			return fmt.Errorf("预读缓冲必须在 1 到 1440 分钟之间")
		}
	}
	return nil
}

func parseEnOSTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("不能为空")
	}
	t, err := time.ParseInLocation(enos.TimeLayout, s, enos.CST)
	if err != nil {
		return time.Time{}, fmt.Errorf("格式应为 YYYY-MM-DD HH:MM:SS（东八区）")
	}
	return t, nil
}

// resolveEnOSPoint returns the project and point ref a strategy reads. Strategies that still use
// the legacy asset/point fields are looked up in the project store.
func resolveEnOSPoint(p *model.StrategyParams) (projectID, pointRef string, err error) {
	if p.EnOSProjectID != "" {
		if p.EnOSPointRef == "" {
			return "", "", fmt.Errorf("未选择 EnOS 测点")
		}
		return p.EnOSProjectID, p.EnOSPointRef, nil
	}
	if p.EnOSAssetID == "" || p.EnOSPointID == "" {
		return "", "", fmt.Errorf("未选择 EnOS 项目和测点")
	}
	if GlobalEnOSSource == nil {
		return "", "", fmt.Errorf("EnOS 功能不可用")
	}
	pid, ref, ok := GlobalEnOSSource.FindPoint(p.EnOSAssetID, p.EnOSPointID)
	if !ok {
		return "", "", fmt.Errorf("资产 %s 的测点 %s 不在任何 EnOS 项目中", p.EnOSAssetID, p.EnOSPointID)
	}
	return pid, ref, nil
}

// doEnOSReplay runs one tick of an EnOS strategy.
//
// Realtime mode writes the EnOS value at now minus enos.RealtimeLag, and holds the last
// written value while no fresh data is available.
// History mode advances a replay clock from the range start at the configured speed. The clock
// pauses while the required data is not loaded yet, so the output never skips ahead of its data.
func (sr *strategyRunner) doEnOSReplay(cfg *model.AutoChangeConfig, state *strategyState) {
	st := &state.enos

	if GlobalEnOSSource == nil {
		sr.enosReportErr(cfg, st, "EnOS 功能不可用")
		sr.enosApplyInit(cfg, st)
		return
	}
	projectID, pointRef, err := resolveEnOSPoint(&cfg.Params)
	if err != nil {
		sr.enosReportErr(cfg, st, err.Error())
		sr.enosApplyInit(cfg, st)
		return
	}

	now := enosNow()
	req := enos.Request{ProjectID: projectID, PointID: pointRef}
	var tMs int64

	if cfg.Params.EnOSMode == enosModeHistory {
		start, errS := parseEnOSTime(cfg.Params.EnOSStartTime)
		end, errE := parseEnOSTime(cfg.Params.EnOSEndTime)
		if errS != nil || errE != nil {
			sr.enosReportErr(cfg, st, "历史回放时间范围无效")
			sr.enosApplyInit(cfg, st)
			return
		}
		if !st.started {
			st.started = true
			st.clockMs = start.UnixMilli()
			st.lastTick = now
			st.owner = fmt.Sprintf("%s#%d#%d", sr.instanceID, cfg.PointIOA, now.UnixNano())
		}
		if st.finished {
			return
		}
		req.Mode = enos.ModeHistory
		req.StartMs = start.UnixMilli()
		req.EndMs = end.UnixMilli()
		req.BufferMin = cfg.Params.EnOSBufferMinutes
		req.Owner = st.owner

		feed, err := GlobalEnOSSource.Acquire(req)
		if err != nil {
			sr.enosReportErr(cfg, st, err.Error())
			sr.enosApplyInit(cfg, st)
			return
		}

		elapsed := now.Sub(st.lastTick)
		st.lastTick = now
		speed := cfg.Params.EnOSReplaySpeed
		if speed <= 0 {
			speed = 1
		}
		target := st.clockMs + int64(float64(elapsed.Milliseconds())*speed)
		if target >= req.EndMs {
			target = req.EndMs
			st.finished = true
		}
		if feed.Covered(target) {
			st.clockMs = target
		}
		tMs = st.clockMs

		value, ok := feed.Lookup(tMs)
		if !ok {
			sr.enosApplyInit(cfg, st)
			return
		}
		sr.enosWrite(cfg, st, value)
		sr.enosReportErr(cfg, st, "")
		return
	}

	// Realtime mode.
	req.Mode = enos.ModeRealtime
	feed, err := GlobalEnOSSource.Acquire(req)
	if err != nil {
		sr.enosReportErr(cfg, st, err.Error())
		sr.enosApplyInit(cfg, st)
		return
	}
	tMs = now.Add(-enos.RealtimeLag).UnixMilli()
	if !feed.Covered(tMs) {
		// The feed has not loaded data for this time yet. Keep the last written value.
		sr.enosApplyInit(cfg, st)
		return
	}
	value, ok := feed.Lookup(tMs)
	if !ok {
		sr.enosApplyInit(cfg, st)
		return
	}
	sr.enosWrite(cfg, st, value)
	sr.enosReportErr(cfg, st, "")
}

// enosWrite writes a value when it differs from the last one written by this run.
func (sr *strategyRunner) enosWrite(cfg *model.AutoChangeConfig, st *enosRunState, value float64) {
	// 根据输出模式处理值
	switch cfg.Params.EnOSOutputMode {
	case "min_with_target":
		if cfg.Params.EnOSTargetIOA != 0 {
			if targetPoint, ok := sr.store.Get(cfg.Params.EnOSTargetIOA); ok {
				value = min(value, targetPoint.Value)
			}
		}
	case "max_with_target":
		if cfg.Params.EnOSTargetIOA != 0 {
			if targetPoint, ok := sr.store.Get(cfg.Params.EnOSTargetIOA); ok {
				value = max(value, targetPoint.Value)
			}
		}
	case "direct", "":
		// 直接使用回放值
	}

	st.initApplied = true
	if st.written && st.lastWritten == value {
		return
	}
	p, err := sr.store.SetValue(cfg.PointIOA, value)
	if err != nil {
		sr.enosReportErr(cfg, st, fmt.Sprintf("写入测点失败: %v", err))
		return
	}
	st.lastWritten = value
	st.written = true
	sr.publisher.Publish(p)
}

// enosApplyInit writes the initial value once, before the first EnOS value is written.
func (sr *strategyRunner) enosApplyInit(cfg *model.AutoChangeConfig, st *enosRunState) {
	if st.initApplied {
		return
	}
	st.initApplied = true
	p, err := sr.store.SetValue(cfg.PointIOA, cfg.Params.EnOSInitValue)
	if err != nil {
		return
	}
	st.lastWritten = cfg.Params.EnOSInitValue
	st.written = true
	sr.publisher.Publish(p)
}

// enosReportErr logs an EnOS problem once, until the message changes.
func (sr *strategyRunner) enosReportErr(cfg *model.AutoChangeConfig, st *enosRunState, msg string) {
	if msg == st.lastErr {
		return
	}
	st.lastErr = msg
	if msg != "" {
		slog.Warn("EnOS策略", "ioa", cfg.PointIOA, "error", msg)
	}
}
