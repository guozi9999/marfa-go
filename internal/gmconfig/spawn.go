package gmconfig

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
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

// SpawnEdit 描述对单条刷新记录的修改。
type SpawnEdit struct {
	Row      int  `json:"row"`
	Count    *int `json:"count"`
	Interval *int `json:"interval"`
}

// EditSpawnTable 只替换指定刷新点的数量和分钟数，保留其他字段和注释。
func EditSpawnTable(data []byte, edits []SpawnEdit) ([]byte, error) {
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(append([]byte(nil), data...), '\n')
	}
	document, err := hujson.Parse(data)
	if err != nil {
		return nil, err
	}
	seen := make(map[int]bool, len(edits))
	for _, edit := range edits {
		if seen[edit.Row] || edit.Row < 0 || (edit.Count == nil && edit.Interval == nil) {
			return nil, fmt.Errorf("第 %d 条刷新记录无效或重复", edit.Row+1)
		}
		seen[edit.Row] = true
		row := document.Find("/spawns/" + strconv.Itoa(edit.Row))
		if row == nil {
			return nil, fmt.Errorf("第 %d 条刷新记录不存在", edit.Row+1)
		}
		if edit.Count != nil {
			field := row.Find("/count")
			if field == nil || *edit.Count < 1 || *edit.Count > MaxSpawnCount {
				return nil, fmt.Errorf("第 %d 条刷新记录的数量无效", edit.Row+1)
			}
			field.Value = hujson.Int(int64(*edit.Count))
		}
		if edit.Interval != nil {
			object, ok := row.Value.(*hujson.Object)
			if !ok || *edit.Interval < 1 || int64(*edit.Interval) > MaxSpawnMinutes {
				return nil, fmt.Errorf("第 %d 条刷新记录的间隔无效", edit.Row+1)
			}
			value := hujson.Int(int64(*edit.Interval))
			if field := row.Find("/interval"); field != nil {
				field.Value = value
			} else {
				object.Members = append(object.Members, hujson.ObjectMember{
					Name:  hujson.Value{BeforeExtra: []byte(" "), Value: hujson.String("interval")},
					Value: hujson.Value{BeforeExtra: []byte(" "), Value: value},
				})
			}
		}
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
