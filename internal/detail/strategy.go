package detail

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gridsim/internal/model"
	"gridsim/pkg/config"
	"gridsim/pkg/library"
)

type resolvedIOA struct {
	InstanceID string
	IOA        uint32
	RawKey     string
}

type strategyRunner struct {
	store      *library.Store
	publisher  publisher
	configDir  string
	instanceID string
	provider   StoreProvider
}

func newStrategyRunner(store *library.Store, pub publisher, cfgDir, instanceID string, provider StoreProvider) *strategyRunner {
	return &strategyRunner{
		store:      store,
		publisher:  pub,
		configDir:  cfgDir,
		instanceID: instanceID,
		provider:   provider,
	}
}

func (sr *strategyRunner) runOnce(cfg *model.AutoChangeConfig, state *strategyState) {
	switch cfg.Strategy {
	case model.StrategyIncrement:
		sr.doIncrement(cfg, state)
	case model.StrategyRandom:
		sr.doRandom(cfg)
	case model.StrategyCSV:
		sr.doCSV(cfg, state)
	case model.StrategyMax:
		sr.doMaxMin(cfg, true)
	case model.StrategyMin:
		sr.doMaxMin(cfg, false)
	case model.StrategySOC:
		sr.doSOC(cfg, state)
	case model.StrategyEnergy:
		sr.doEnergy(cfg, state)
	case model.StrategyCustomFormula:
		sr.doCustomFormula(cfg, state)
	case model.StrategyManual:
	case model.StrategyTimestamp:
		sr.doTimestamp(cfg)
	case model.StrategyEnOSReplay:
		sr.doEnOSReplay(cfg, state)
	}
}

type strategyState struct {
	csvRows       []csvRow
	csvIndex      int
	csvMTime      int64
	csvStartTime  time.Time
	currentSOC    float64
	currentEnergy float64
}

type csvRow struct {
	delay   time.Duration
	absTime time.Time
	value   float64
	values  map[int]float64
}

func (sr *strategyRunner) doIncrement(cfg *model.AutoChangeConfig, state *strategyState) {
	p, ok := sr.store.Get(cfg.PointIOA)
	if !ok {
		return
	}
	next := p.Value + cfg.Params.Step
	if cfg.Params.MaxValue > 0 && next > cfg.Params.MaxValue {
		next = cfg.Params.StartValue
	}
	sr.store.SetValue(cfg.PointIOA, next)
	sr.publisher.Publish(p)
}

func (sr *strategyRunner) doRandom(cfg *model.AutoChangeConfig) {
	minV := cfg.Params.MinValue
	maxV := cfg.Params.MaxValueR
	if maxV <= minV {
		maxV = minV + 1
	}
	val := minV + rand.Float64()*(maxV-minV)
	if cfg.Params.DecimalPlaces == 1 {
		val = math.Round(val*10) / 10
	} else {
		val = math.Round(val)
	}
	p, ok := sr.store.Get(cfg.PointIOA)
	if !ok {
		return
	}
	sr.store.SetValue(cfg.PointIOA, val)
	sr.publisher.Publish(p)
}

func (sr *strategyRunner) doCSV(cfg *model.AutoChangeConfig, state *strategyState) {
	if !sr.ensureCSVRows(cfg, state) {
		return
	}
	if len(state.csvRows) == 0 {
		return
	}

	if state.csvStartTime.IsZero() {
		state.csvStartTime = time.Now()
		state.csvIndex = 0
	}

	elapsed := time.Since(state.csvStartTime)
	isAbsolute := strings.EqualFold(cfg.Params.TimeFormat, "absolute")
	isMulti := cfg.Params.CSVColumnMap != ""

	for state.csvIndex < len(state.csvRows) {
		row := state.csvRows[state.csvIndex]
		var apply bool
		if isAbsolute {
			apply = !time.Now().Before(row.absTime)
		} else {
			apply = elapsed >= row.delay
		}
		if apply {
			if isMulti {
				var colMap map[int]uint32
				if err := json.Unmarshal([]byte(cfg.Params.CSVColumnMap), &colMap); err != nil {
					return
				}
				for colIdx, ioa := range colMap {
					if val, ok := row.values[colIdx]; ok {
						p, ok := sr.store.Get(ioa)
						if !ok {
							continue
						}
						sr.store.SetValue(ioa, val)
						sr.publisher.Publish(p)
					}
				}
			} else {
				p, ok := sr.store.Get(cfg.PointIOA)
				if !ok {
					return
				}
				sr.store.SetValue(cfg.PointIOA, row.value)
				sr.publisher.Publish(p)
			}
			state.csvIndex++
		} else {
			break
		}
	}

	if state.csvIndex >= len(state.csvRows) {
		if isAbsolute {
			return
		}
		// Check loop flag (default true = loop)
		shouldLoop := true
		if cfg.Params.CSVLoop != nil {
			shouldLoop = *cfg.Params.CSVLoop
		}
		if !shouldLoop {
			return
		}
		state.csvStartTime = time.Now()
		state.csvIndex = 0
	}
}

func (sr *strategyRunner) ensureCSVRows(cfg *model.AutoChangeConfig, state *strategyState) bool {
	csvPath := filepath.Join(sr.configDir, "csv", sr.instanceID, filepath.Base(cfg.Params.CSVFileName))
	if _, err := os.Stat(csvPath); os.IsNotExist(err) {
		csvPath = filepath.Join(sr.configDir, "csv", filepath.Base(cfg.Params.CSVFileName))
	}

	if state.csvRows != nil {
		if info, err := os.Stat(csvPath); err == nil {
			if info.ModTime().Unix() == state.csvMTime {
				return true
			}
		}
	}

	state.csvRows = sr.loadCSVRows(cfg)
	if state.csvRows == nil {
		return false
	}

	if info, err := os.Stat(csvPath); err == nil {
		state.csvMTime = info.ModTime().Unix()
	}

	return true
}

func (sr *strategyRunner) loadCSVRows(cfg *model.AutoChangeConfig) []csvRow {
	csvPath := filepath.Join(sr.configDir, "csv", sr.instanceID, filepath.Base(cfg.Params.CSVFileName))
	if _, err := os.Stat(csvPath); os.IsNotExist(err) {
		csvPath = filepath.Join(sr.configDir, "csv", filepath.Base(cfg.Params.CSVFileName))
	}
	f, err := os.Open(csvPath)
	if err != nil {
		return nil
	}
	defer f.Close()

	rows, err := csv.NewReader(f).ReadAll()
	if err != nil || len(rows) < 2 {
		return nil
	}

	var colMap map[int]uint32
	if cfg.Params.CSVColumnMap != "" {
		json.Unmarshal([]byte(cfg.Params.CSVColumnMap), &colMap)
	}
	isMulti := len(colMap) > 0

	var result []csvRow
	if strings.EqualFold(cfg.Params.TimeFormat, "absolute") {
		now := time.Now()
		for i := 1; i < len(rows); i++ {
			if len(rows[i]) < 2 {
				continue
			}
			t, err := time.Parse("15:04:05", strings.TrimSpace(rows[i][0]))
			if err != nil {
				continue
			}
			rowTime := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), t.Second(), 0, now.Location())

			r := csvRow{absTime: rowTime}
			if len(rows[i]) >= 2 {
				r.value, _ = strconv.ParseFloat(strings.TrimSpace(rows[i][1]), 64)
			}
			if isMulti {
				r.values = make(map[int]float64)
				for colIdx := 1; colIdx < len(rows[i]); colIdx++ {
					r.values[colIdx], _ = strconv.ParseFloat(strings.TrimSpace(rows[i][colIdx]), 64)
				}
			}
			result = append(result, r)
		}
	} else {
		for i := 1; i < len(rows); i++ {
			if len(rows[i]) < 2 {
				continue
			}
			delayStr := strings.TrimSpace(rows[i][0])
			d, err := strconv.Atoi(delayStr)
			if err != nil {
				continue
			}
			unit := time.Millisecond
			if strings.EqualFold(cfg.Params.TimeUnit, "s") {
				unit = time.Second
			}

			r := csvRow{}
			if len(rows[i]) >= 2 {
				r.value, _ = strconv.ParseFloat(strings.TrimSpace(rows[i][1]), 64)
			}
			if isMulti {
				r.values = make(map[int]float64)
				for colIdx := 1; colIdx < len(rows[i]); colIdx++ {
					r.values[colIdx], _ = strconv.ParseFloat(strings.TrimSpace(rows[i][colIdx]), 64)
				}
			}
			r.delay = time.Duration(d) * unit
			result = append(result, r)
		}
	}
	return result
}

func (sr *strategyRunner) doMaxMin(cfg *model.AutoChangeConfig, isMax bool) {
	ioas := parseIOAList(cfg.Params.ParaA)
	if len(ioas) == 0 {
		return
	}
	var values []float64
	for _, ioa := range ioas {
		if p, ok := sr.store.Get(ioa); ok {
			values = append(values, p.Value)
		}
	}
	if len(values) == 0 {
		return
	}
	result := values[0]
	for _, v := range values[1:] {
		if isMax {
			if v > result {
				result = v
			}
		} else {
			if v < result {
				result = v
			}
		}
	}
	if cfg.Params.ParaB != "" {
		if b, err := strconv.ParseUint(cfg.Params.ParaB, 10, 32); err == nil {
			if p, ok := sr.store.Get(uint32(b)); ok {
				if !p.BoolValue {
					result = 0
				}
			}
		}
	}
	p, ok := sr.store.Get(cfg.PointIOA)
	if !ok {
		return
	}
	sr.store.SetValue(cfg.PointIOA, result)
	sr.publisher.Publish(p)
}

func (sr *strategyRunner) doSOC(cfg *model.AutoChangeConfig, state *strategyState) {
	if cfg.Params.RatedCap <= 0 {
		return
	}
	p, ok := sr.store.Get(cfg.Params.PowerIOA)
	if !ok {
		return
	}
	// 积分步长 = 实际执行周期（毫秒→小时），与 engine ticker 周期保持一致，
	// 保证积分速率与真实时间同步（单位：kW × h / kWh × 100 = %）
	period := cfg.Params.PeriodMs
	if period < 100 {
		period = 100
	}
	T := float64(period) / 3600000.0
	deltaSOC := p.Value * T / cfg.Params.RatedCap * 100
	state.currentSOC += deltaSOC
	if state.currentSOC > 100 {
		state.currentSOC = 100
	}
	if state.currentSOC < 0 {
		state.currentSOC = 0
	}
	target, ok := sr.store.Get(cfg.PointIOA)
	if !ok {
		return
	}
	sr.store.SetValue(cfg.PointIOA, state.currentSOC)
	sr.publisher.Publish(target)
}

func (sr *strategyRunner) doEnergy(cfg *model.AutoChangeConfig, state *strategyState) {
	p, ok := sr.store.Get(cfg.Params.EnergyPowerIOA)
	if !ok {
		return
	}
	T := float64(cfg.Params.EnergyPeriodMs) / 3600000.0
	if cfg.Params.StatType == 0 && p.Value > 0 {
		state.currentEnergy += p.Value * T
	} else if cfg.Params.StatType == 1 && p.Value < 0 {
		state.currentEnergy += math.Abs(p.Value) * T
	}
	target, ok := sr.store.Get(cfg.PointIOA)
	if !ok {
		return
	}
	sr.store.SetValue(cfg.PointIOA, state.currentEnergy)
	sr.publisher.Publish(target)
}

func (sr *strategyRunner) doCustomFormula(cfg *model.AutoChangeConfig, state *strategyState) {
	ioas := parseCrossIOAList(cfg.Params.CustomIOAs)
	if len(ioas) < 2 {
		slog.Warn("自定义公式: 关联测点不足2个，跳过", "ioa", cfg.PointIOA)
		return
	}

	// Collect all values from local and cross-instance stores
	values := make(map[string]float64)
	hasFailure := false

	for _, ri := range ioas {
		var p *config.Point
		var ok bool

		if ri.InstanceID == "" || ri.InstanceID == sr.instanceID {
			p, ok = sr.store.Get(ri.IOA)
		} else {
			remoteStore := sr.provider.GetStore(ri.InstanceID)
			if remoteStore != nil {
				p, ok = remoteStore.Get(ri.IOA)
			} else {
				slog.Warn("自定义公式: 跨实例Store不可用",
					"targetIOA", cfg.PointIOA,
					"remoteInstance", ri.InstanceID,
					"remoteIOA", ri.IOA)
			}
		}
		if !ok {
			slog.Warn("自定义公式: 测点不可用，跳过本次计算",
				"targetIOA", cfg.PointIOA,
				"ref", ri.RawKey)
			hasFailure = true
			break
		}
		values[ri.RawKey] = p.Value
	}
	if hasFailure {
		return
	}

	formula := cfg.Params.CustomFormula
	for idx, ri := range ioas {
		placeholder := fmt.Sprintf("{%d}", idx)
		formula = strings.ReplaceAll(formula, placeholder, fmt.Sprintf("%f", values[ri.RawKey]))
	}

	result, err := evaluateExpression(formula)
	if err != nil {
		slog.Warn("自定义公式计算失败", "formula", formula, "error", err)
		return
	}
	p, ok := sr.store.Get(cfg.PointIOA)
	if !ok {
		return
	}
	sr.store.SetValue(cfg.PointIOA, result)
	sr.publisher.Publish(p)
}

// parseCrossIOAList 解析跨实例测点列表。
// 格式: "16385;inst-abc:30001;inst-def:40005"
// 本实例用 "" 表示（空 instanceID），如 "16385"。
func parseCrossIOAList(s string) []resolvedIOA {
	parts := strings.Split(s, ";")
	var result []resolvedIOA
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if idx := strings.Index(p, ":"); idx > 0 {
			instID := p[:idx]
			ioaStr := p[idx+1:]
			ioa, err := strconv.ParseUint(strings.TrimSpace(ioaStr), 10, 32)
			if err != nil || ioa == 0 {
				continue
			}
			result = append(result, resolvedIOA{
				InstanceID: instID,
				IOA:        uint32(ioa),
				RawKey:     p,
			})
		} else {
			ioa, err := strconv.ParseUint(p, 10, 32)
			if err != nil || ioa == 0 {
				continue
			}
			result = append(result, resolvedIOA{
				InstanceID: "",
				IOA:        uint32(ioa),
				RawKey:     p,
			})
		}
	}
	return result
}

// evaluateExpression evaluates a simple arithmetic expression with + - * / ( )
func evaluateExpression(expr string) (float64, error) {
	// Remove spaces
	expr = strings.ReplaceAll(expr, " ", "")
	if expr == "" {
		return 0, fmt.Errorf("empty expression")
	}
	result, pos, err := parseExpr(expr, 0)
	if err != nil {
		return 0, err
	}
	if pos < len(expr) {
		return 0, fmt.Errorf("unexpected character at position %d", pos)
	}
	return result, nil
}

func parseExpr(s string, pos int) (float64, int, error) {
	left, pos, err := parseTerm(s, pos)
	if err != nil {
		return 0, pos, err
	}
	for pos < len(s) && (s[pos] == '+' || s[pos] == '-') {
		op := s[pos]
		pos++
		right, newPos, err := parseTerm(s, pos)
		if err != nil {
			return 0, newPos, err
		}
		if op == '+' {
			left += right
		} else {
			left -= right
		}
		pos = newPos
	}
	return left, pos, nil
}

func parseTerm(s string, pos int) (float64, int, error) {
	left, pos, err := parseFactor(s, pos)
	if err != nil {
		return 0, pos, err
	}
	for pos < len(s) && (s[pos] == '*' || s[pos] == '/') {
		op := s[pos]
		pos++
		right, newPos, err := parseFactor(s, pos)
		if err != nil {
			return 0, newPos, err
		}
		if op == '*' {
			left *= right
		} else {
			if right == 0 {
				return 0, newPos, fmt.Errorf("division by zero")
			}
			left /= right
		}
		pos = newPos
	}
	return left, pos, nil
}

func parseFactor(s string, pos int) (float64, int, error) {
	if pos >= len(s) {
		return 0, pos, fmt.Errorf("unexpected end of expression")
	}
	if s[pos] == '(' {
		pos++ // skip '('
		val, pos, err := parseExpr(s, pos)
		if err != nil {
			return 0, pos, err
		}
		if pos >= len(s) || s[pos] != ')' {
			return 0, pos, fmt.Errorf("missing closing parenthesis")
		}
		pos++ // skip ')'
		return val, pos, nil
	}
	// Parse number: [-]digits[.digits]
	negative := false
	if s[pos] == '-' {
		negative = true
		pos++
	} else if s[pos] == '+' {
		pos++
	}
	start := pos
	for pos < len(s) && (isDigit(s[pos]) || s[pos] == '.') {
		pos++
	}
	if pos == start {
		return 0, pos, fmt.Errorf("expected number at position %d", start)
	}
	numStr := s[start:pos]
	val, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return 0, pos, fmt.Errorf("invalid number: %s", numStr)
	}
	if negative {
		val = -val
	}
	return val, pos, nil
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func parseIOAList(s string) []uint32 {
	parts := strings.Split(s, ";")
	var result []uint32
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		v, err := strconv.ParseUint(p, 10, 32)
		if err != nil {
			continue
		}
		result = append(result, uint32(v))
	}
	return result
}
// doTimestamp 实现时间戳策略，将时间戳拆分为高低两个测点
func (sr *strategyRunner) doTimestamp(cfg *model.AutoChangeConfig) {
	// 检查必需的参数
	if cfg.Params.TimestampHighIOA == 0 || cfg.Params.TimestampLowIOA == 0 {
		slog.Warn("时间戳策略: 未配置高低位测点IOA", "ioa", cfg.PointIOA)
		return
	}

	// 获取当前时间
	now := time.Now()
	var targetTime time.Time

	// 根据时间戳模式选择目标时间
	switch strings.ToLower(cfg.Params.TimestampMode) {
	case "current":
		targetTime = now
	case "next_quarter":
		// 计算下一个整十五分钟
		minutes := now.Minute()
		minutesToAdd := 15 - (minutes % 15)
		targetTime = now.Add(time.Duration(minutesToAdd) * time.Minute)
		// 归零秒和纳秒
		targetTime = targetTime.Truncate(time.Minute)
	case "next_hour":
		// 计算下一个整点
		targetTime = now.Add(time.Hour).Truncate(time.Hour)
	default:
		// 默认使用当前时间
		targetTime = now
		slog.Debug("时间戳策略: 使用默认模式current", "ioa", cfg.PointIOA)
	}

	// 根据时间戳格式转换为对应的时间戳
	var timestamp uint64
	switch strings.ToLower(cfg.Params.TimestampFormat) {
	case "milliseconds":
		timestamp = uint64(targetTime.UnixNano() / 1e6) // 毫秒时间戳
	case "seconds":
		fallthrough
	default:
		timestamp = uint64(targetTime.Unix()) // 秒级时间戳
		slog.Debug("时间戳策略: 使用秒级时间戳格式", "ioa", cfg.PointIOA)
	}

	// 将64位时间戳拆分为两个32位整数（高位和低位）
	// 注意：32位整数最大为4294967295，但时间戳可能会超过这个范围
	// 所以我们需要更合理的拆分方式
	high := uint32((timestamp >> 16) & 0xFFFF)  // 取高16位
	low := uint32(timestamp & 0xFFFF)           // 取低16位

	// 获取测点
	highPoint, highOk := sr.store.Get(cfg.Params.TimestampHighIOA)
	lowPoint, lowOk := sr.store.Get(cfg.Params.TimestampLowIOA)

	if !highOk || !lowOk {
		slog.Warn("时间戳策略: 高低位测点不存在", 
			"ioa", cfg.PointIOA, 
			"high_ioa", cfg.Params.TimestampHighIOA, 
			"low_ioa", cfg.Params.TimestampLowIOA)
		return
	}

	// 写入高位测点
	sr.store.SetValue(cfg.Params.TimestampHighIOA, float64(high))
	sr.publisher.Publish(highPoint)

	// 写入低位测点
	sr.store.SetValue(cfg.Params.TimestampLowIOA, float64(low))
	sr.publisher.Publish(lowPoint)

	// 记录日志用于调试
	slog.Debug("时间戳策略: 已更新时间戳", 
		"target_time", targetTime.Format("2006-01-02 15:04:05"),
		"timestamp", timestamp,
		"high", high,
		"low", low,
		"high_ioa", cfg.Params.TimestampHighIOA,
		"low_ioa", cfg.Params.TimestampLowIOA)
}


// EnOSProvider 接口定义 EnOS 回放提供者需要实现的方法
type EnOSProvider interface {
	IsRunning() bool
	ReplayNowMs() int64
	GetValue(assetID, pointID string, currentTimeMs int64) (float64, bool)
}

// GlobalEnOSProvider 全局 EnOS 回放提供者实例
var GlobalEnOSProvider EnOSProvider

// doEnOSReplay 实现 EnOS 实时数据回放策略
func (sr *strategyRunner) doEnOSReplay(cfg *model.AutoChangeConfig, state *strategyState) {
	// 检查全局 Provider 是否初始化
	if GlobalEnOSProvider == nil {
		slog.Warn("EnOS回放策略: 全局Provider未初始化", "ioa", cfg.PointIOA)
		return
	}

	// 检查 Provider 是否运行
	if !GlobalEnOSProvider.IsRunning() {
		slog.Warn("EnOS回放策略: Provider未运行", "ioa", cfg.PointIOA)
		return
	}

	// 获取测点映射参数
	assetID := cfg.Params.EnOSAssetID
	pointID := cfg.Params.EnOSPointID

	if assetID == "" || pointID == "" {
		slog.Warn("EnOS回放策略: 未配置资产ID或测点ID",
			"ioa", cfg.PointIOA,
			"asset_id", assetID,
			"point_id", pointID)
		return
	}

	// 获取当前回放时刻
	replayNowMs := GlobalEnOSProvider.ReplayNowMs()
	if replayNowMs == 0 {
		slog.Debug("EnOS回放策略: 尚无数据", "asset_id", assetID, "point_id", pointID)
		return
	}

	// 从 Provider 获取值
	value, ok := GlobalEnOSProvider.GetValue(assetID, pointID, replayNowMs)
	if !ok {
		slog.Debug("EnOS回放策略: 无数据",
			"asset_id", assetID,
			"point_id", pointID,
			"replay_time_ms", replayNowMs)
		return
	}

	// 获取目标测点
	p, ok := sr.store.Get(cfg.PointIOA)
	if !ok {
		slog.Warn("EnOS回放策略: 目标测点不存在", "ioa", cfg.PointIOA)
		return
	}

	// 更新测点值
	sr.store.SetValue(cfg.PointIOA, value)
	sr.publisher.Publish(p)

	slog.Debug("EnOS回放策略: 已更新测点",
		"ioa", cfg.PointIOA,
		"asset_id", assetID,
		"point_id", pointID,
		"value", value)
}
