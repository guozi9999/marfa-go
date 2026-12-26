package gmconfig

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/tailscale/hujson"
)

const (
	// SpawnFile 是刷怪配置相对 serverconfig 的路径。
	SpawnFile = "monsters/mon_gen.jsonc"
	// DefaultSpawnMinutes 是未配置间隔时的默认刷新分钟数。
	DefaultSpawnMinutes = 10
	// MaxSpawnCount 是单个刷新点允许保存的最大基础数量。
	MaxSpawnCount = math.MaxInt32 / (10 * MaxSpawnMultiplier)
	// MaxSpawnMinutes 是单个刷新点允许保存的最大刷新间隔分钟数。
	MaxSpawnMinutes = math.MaxInt64 / int64(time.Minute/time.Millisecond)
)

// Spawn 是 mon_gen.jsonc 中的一条刷怪配置。
type Spawn struct {
	MapName  string `json:"mapName"`
	X        int    `json:"x"`
	Y        int    `json:"y"`
	Name     string `json:"name"`
	Range    int    `json:"range"`
	Count    int    `json:"count"`
	Interval int    `json:"interval"`
}

// SpawnTable 是 mon_gen.jsonc 的顶层结构。
type SpawnTable struct {
	Spawns []Spawn `json:"spawns"`
}

// SpawnEdit 描述对单条刷新记录的修改（所有字段可选，至少修改一项）。
type SpawnEdit struct {
	Row      int     `json:"row"`
	MapName  *string `json:"mapName,omitempty"`
	Name     *string `json:"name,omitempty"`
	X        *int    `json:"x,omitempty"`
	Y        *int    `json:"y,omitempty"`
	Range    *int    `json:"range,omitempty"`
	Count    *int    `json:"count,omitempty"`
	Interval *int    `json:"interval,omitempty"`
}

func (e SpawnEdit) isEmpty() bool {
	return e.MapName == nil && e.Name == nil && e.X == nil && e.Y == nil &&
		e.Range == nil && e.Count == nil && e.Interval == nil
}

// EditSpawnTable 只替换指定刷新点的字段，保留其他字段和注释。
func EditSpawnTable(data []byte, edits []SpawnEdit) ([]byte, error) {
	return ApplySpawnChanges(data, edits, nil, nil)
}

func setObjectField(obj *hujson.Object, key string, val hujson.Value) {
	for i := range obj.Members {
		if lit, ok := obj.Members[i].Name.Value.(hujson.Literal); ok && lit.String() == key {
			obj.Members[i].Value.Value = val.Value
			return
		}
	}
	obj.Members = append(obj.Members, hujson.ObjectMember{
		Name:  hujson.Value{BeforeExtra: []byte(" "), Value: hujson.String(key)},
		Value: hujson.Value{BeforeExtra: []byte(" "), Value: val.Value},
	})
}

func validateSpawn(s Spawn) error {
	if s.MapName == "" {
		return fmt.Errorf("地图编号不能为空")
	}
	if s.Name == "" {
		return fmt.Errorf("怪物名称不能为空")
	}
	if s.X < 0 || s.Y < 0 {
		return fmt.Errorf("坐标不能为负数")
	}
	if s.Range < 0 || s.Range > 5000 {
		return fmt.Errorf("刷新半径无效")
	}
	if s.Count < 1 || s.Count > MaxSpawnCount {
		return fmt.Errorf("刷新数量无效")
	}
	if s.Interval < 1 || int64(s.Interval) > MaxSpawnMinutes {
		return fmt.Errorf("刷新间隔无效")
	}
	return nil
}

// ApplySpawnChanges 对 mon_gen.jsonc 应用修改、删除与新增操作，同时保留原文件注释。
func ApplySpawnChanges(data []byte, edits []SpawnEdit, adds []Spawn, deletes []int) ([]byte, error) {
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(append([]byte(nil), data...), '\n')
	}
	document, err := hujson.Parse(data)
	if err != nil {
		return nil, err
	}
	spawnsVal := document.Find("/spawns")
	if spawnsVal == nil {
		return nil, fmt.Errorf("缺少 spawns 数组")
	}
	arr, ok := spawnsVal.Value.(*hujson.Array)
	if !ok {
		return nil, fmt.Errorf("spawns 字段不是数组")
	}

	deleteSet := make(map[int]bool, len(deletes))
	for _, row := range deletes {
		if row < 0 || row >= len(arr.Elements) {
			return nil, fmt.Errorf("待删除的第 %d 条刷新记录不存在", row+1)
		}
		deleteSet[row] = true
	}

	seen := make(map[int]bool, len(edits))
	for _, edit := range edits {
		if seen[edit.Row] || edit.Row < 0 || edit.Row >= len(arr.Elements) || edit.isEmpty() {
			return nil, fmt.Errorf("第 %d 条刷新记录无效或重复", edit.Row+1)
		}
		seen[edit.Row] = true
		if deleteSet[edit.Row] {
			continue
		}
		row := &arr.Elements[edit.Row]
		object, ok := row.Value.(*hujson.Object)
		if !ok {
			return nil, fmt.Errorf("第 %d 条刷新记录格式无效", edit.Row+1)
		}
		if edit.MapName != nil {
			if *edit.MapName == "" {
				return nil, fmt.Errorf("第 %d 条刷新记录的地图不能为空", edit.Row+1)
			}
			setObjectField(object, "mapName", hujson.Value{Value: hujson.String(*edit.MapName)})
		}
		if edit.Name != nil {
			if *edit.Name == "" {
				return nil, fmt.Errorf("第 %d 条刷新记录的怪物名称不能为空", edit.Row+1)
			}
			setObjectField(object, "name", hujson.Value{Value: hujson.String(*edit.Name)})
		}
		if edit.X != nil {
			if *edit.X < 0 {
				return nil, fmt.Errorf("第 %d 条刷新记录的 X 坐标无效", edit.Row+1)
			}
			setObjectField(object, "x", hujson.Value{Value: hujson.Int(int64(*edit.X))})
		}
		if edit.Y != nil {
			if *edit.Y < 0 {
				return nil, fmt.Errorf("第 %d 条刷新记录的 Y 坐标无效", edit.Row+1)
			}
			setObjectField(object, "y", hujson.Value{Value: hujson.Int(int64(*edit.Y))})
		}
		if edit.Range != nil {
			if *edit.Range < 0 || *edit.Range > 5000 {
				return nil, fmt.Errorf("第 %d 条刷新记录的半径无效", edit.Row+1)
			}
			setObjectField(object, "range", hujson.Value{Value: hujson.Int(int64(*edit.Range))})
		}
		if edit.Count != nil {
			if *edit.Count < 1 || *edit.Count > MaxSpawnCount {
				return nil, fmt.Errorf("第 %d 条刷新记录的数量无效", edit.Row+1)
			}
			setObjectField(object, "count", hujson.Value{Value: hujson.Int(int64(*edit.Count))})
		}
		if edit.Interval != nil {
			if *edit.Interval < 1 || int64(*edit.Interval) > MaxSpawnMinutes {
				return nil, fmt.Errorf("第 %d 条刷新记录的间隔无效", edit.Row+1)
			}
			setObjectField(object, "interval", hujson.Value{Value: hujson.Int(int64(*edit.Interval))})
		}
	}

	if len(deleteSet) > 0 {
		kept := make([]hujson.Value, 0, len(arr.Elements)-len(deleteSet))
		for i, elem := range arr.Elements {
			if !deleteSet[i] {
				kept = append(kept, elem)
			}
		}
		arr.Elements = kept
	}

	for i, add := range adds {
		if add.Interval <= 0 {
			add.Interval = DefaultSpawnMinutes
		}
		if err := validateSpawn(add); err != nil {
			return nil, fmt.Errorf("新增的第 %d 条刷新点无效：%w", i+1, err)
		}
		rawObj, err := json.Marshal(add)
		if err != nil {
			return nil, err
		}
		parsed, err := hujson.Parse(rawObj)
		if err != nil {
			return nil, err
		}
		parsed.BeforeExtra = []byte("\n    ")
		arr.Elements = append(arr.Elements, parsed)
	}

	return document.Pack(), nil
}

// ReplaceFile 先写完整的临时文件，再替换配置文件。
func ReplaceFile(path string, data []byte) error {
	info, err := os.Stat(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if info != nil {
		if err := tmp.Chmod(info.Mode().Perm()); err != nil {
			tmp.Close()
			return err
		}
	}
	_, writeErr := tmp.Write(data)
	closeErr := tmp.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}
