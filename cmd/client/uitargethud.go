// 本文件在游戏画面左上角绘制当前锁定目标的名称、类型、状态与血量条。
package main

import (
	"fmt"
	"strings"

	"github.com/guozi9999/marfago/internal/protocol"
)

const (
	targetHUDLeft   = 12
	targetHUDTop    = 10
	targetHUDWidth  = 236
	targetHUDHeight = 54
)

// targetHUDInfo 描述左上角锁定目标面板展示用的纯数据快照。
type targetHUDInfo struct {
	Actor      *Actor
	Name       string
	Tag        string // 怪物 / 玩家 / 魔锁
	Coord      string // 坐标 X:Y
	Statuses   []targetStatusTag
	HP         int
	MaxHP      int
	Ratio      float32
	HPText     string
	NameColor  [4]float32
	MagicLock  bool
}

type targetStatusTag struct {
	Label string
	Color [4]float32
}

// lockedTargetActor 返回当前有效的锁定目标（优先攻击/点击锁定，其次魔法锁定）。
func (s *PlayScene) lockedTargetActor() *Actor {
	if s == nil || s.State == nil || s.State.Actors == nil {
		return nil
	}
	for _, a := range []*Actor{s.targetCret, s.spellTarget} {
		if a != nil && a != s.State.MySelf && !a.Death && !a.Burrowed &&
			s.State.Actors.Get(a.RecogID) == a {
			return a
		}
	}
	return nil
}

// buildTargetHUDInfo 汇总锁定目标的显示文本、状态标签与血量比例。
func (s *PlayScene) buildTargetHUDInfo() (targetHUDInfo, bool) {
	a := s.lockedTargetActor()
	if a == nil {
		return targetHUDInfo{}, false
	}
	name := strings.TrimSpace(a.UserName)
	if name == "" {
		name = "未知目标"
	}
	magicLock := a == s.spellTarget && a != s.targetCret
	tag := "目标"
	switch {
	case magicLock:
		tag = "魔锁"
	case a.Type == ActorHuman:
		tag = "玩家"
	case a.Type == ActorMonster:
		tag = "怪物"
	}

	r, g, b := nameColorRGB(a.NameColor)
	if a.Type == ActorMonster && (a.NameColor == 0 || a.NameColor == 255) {
		r, g, b = 0.94, 0.87, 0.72
	}

	var statuses []targetStatusTag
	if a.State < 0 { // 0x80000000 绿毒
		statuses = append(statuses, targetStatusTag{"绿毒", [4]float32{0.42, 0.92, 0.42, 1}})
	}
	if a.State&0x40000000 != 0 { // 红毒
		statuses = append(statuses, targetStatusTag{"红毒", [4]float32{0.98, 0.42, 0.38, 1}})
	}
	if a.State&protocol.StateStoneMode != 0 || a.State&0x04000000 != 0 {
		statuses = append(statuses, targetStatusTag{"麻痹", [4]float32{0.76, 0.76, 0.80, 1}})
	}
	if a.State&0x00100000 != 0 {
		statuses = append(statuses, targetStatusTag{"盾", [4]float32{0.48, 0.82, 0.98, 1}})
	}

	hp, maxHP := a.HP, a.MaxHP
	var ratio float32
	hpText := "血量未知"
	if maxHP > 0 {
		clamped := clamp(hp, 0, maxHP)
		ratio = float32(clamped) / float32(maxHP)
		pct := clamped * 100 / maxHP
		if clamped > 0 && pct == 0 {
			pct = 1
		}
		hpText = fmt.Sprintf("%d / %d (%d%%)", clamped, maxHP, pct)
	}

	return targetHUDInfo{
		Actor:     a,
		Name:      name,
		Tag:       tag,
		Coord:     fmt.Sprintf("%d:%d", a.CurrX, a.CurrY),
		Statuses:  statuses,
		HP:        hp,
		MaxHP:     maxHP,
		Ratio:     ratio,
		HPText:    hpText,
		NameColor: [4]float32{r, g, b, 1},
		MagicLock: magicLock,
	}, true
}

// renderTargetHUD 在游戏画面左上角绘制当前锁定目标的名称、状态和血量条。
func (s *PlayScene) renderTargetHUD(proj [16]float32) {
	if s.gl == nil || s.text == nil {
		return
	}
	info, ok := s.buildTargetHUDInfo()
	if !ok {
		return
	}

	x, y := float32(targetHUDLeft), float32(targetHUDTop)
	w, h := float32(targetHUDWidth), float32(targetHUDHeight)

	// 复古暗金边框与半透明底板（与 F12 内挂及装备扩展槽统一视觉）。
	s.gl.DrawQuadColor(x+2, y+3, w, h, 0, 0, 0, 0.38, proj)
	s.gl.DrawQuadColor(x, y, w, h, 0.54, 0.44, 0.30, 0.95, proj)
	s.gl.DrawQuadColor(x+1, y+1, w-2, h-2, 0.07, 0.065, 0.06, 0.94, proj)
	s.gl.DrawQuadColor(x+3, y+3, w-6, h-6, 0.12, 0.115, 0.105, 0.90, proj)
	s.gl.DrawQuadColor(x+3, y+3, w-6, 22, 0.18, 0.155, 0.125, 0.92, proj)
	s.gl.DrawQuadColor(x+3, y+25, w-6, 1, 0.34, 0.28, 0.20, 0.9, proj)

	// 右侧坐标与异常状态标签，从右向左排布并留出左侧名称可用宽度。
	rightX := int(x+w) - 8
	coordW := s.text.MeasureText(info.Coord)
	rightX -= coordW
	s.text.DrawText(info.Coord, float32(rightX), y+8, 0.68, 0.65, 0.58, 1, proj)
	for i := len(info.Statuses) - 1; i >= 0; i-- {
		st := info.Statuses[i]
		sw := s.text.MeasureText(st.Label)
		rightX -= sw + 5
		if rightX <= int(x)+96 {
			rightX += sw + 5
			break
		}
		s.text.DrawTextOutline(st.Label, float32(rightX), y+8, st.Color[0], st.Color[1], st.Color[2], 1, 0, 0, 0, 0.9, proj)
	}

	// 左侧类型标签 + 锁定目标名称。
	tagBg := [4]float32{0.34, 0.25, 0.15, 0.95}
	tagFg := [4]float32{0.93, 0.80, 0.56, 1}
	if info.MagicLock {
		tagBg = [4]float32{0.28, 0.20, 0.38, 0.95}
		tagFg = [4]float32{0.84, 0.68, 1.0, 1}
	} else if info.Actor.Type == ActorHuman {
		tagBg = [4]float32{0.18, 0.27, 0.38, 0.95}
		tagFg = [4]float32{0.72, 0.87, 1.0, 1}
	}
	tagW := s.text.MeasureText(info.Tag) + 8
	s.gl.DrawQuadColor(x+7, y+6, float32(tagW), 16, tagBg[0], tagBg[1], tagBg[2], tagBg[3], proj)
	s.text.DrawText(info.Tag, x+11, y+8, tagFg[0], tagFg[1], tagFg[2], tagFg[3], proj)

	nameLeft := int(x) + 7 + tagW + 6
	maxNameW := max(24, rightX-nameLeft-6)
	displayName := fitTextWidth(info.Name, maxNameW, s.text.MeasureText)
	s.text.DrawTextOutline(displayName, float32(nameLeft), y+8,
		info.NameColor[0], info.NameColor[1], info.NameColor[2], info.NameColor[3], 0, 0, 0, 0.95, proj)

	// 底部血量条 + 居中血量数值与百分比。
	barX, barY := x+8, y+30
	barW, barH := w-16, float32(16)
	s.gl.DrawQuadColor(barX-1, barY-1, barW+2, barH+2, 0.32, 0.26, 0.20, 0.95, proj)
	s.gl.DrawQuadColor(barX, barY, barW, barH, 0.06, 0.04, 0.035, 0.96, proj)
	if info.Ratio > 0 {
		fillW := max(float32(1), barW*info.Ratio)
		s.gl.DrawQuadColor(barX, barY, fillW, barH, 0.66, 0.14, 0.11, 1, proj)
		s.gl.DrawQuadColor(barX, barY, fillW, 3, 0.85, 0.34, 0.25, 1, proj)
		s.gl.DrawQuadColor(barX, barY+barH-2, fillW, 2, 0.45, 0.08, 0.07, 1, proj)
	}
	hpW := s.text.RenderWidth(info.HPText)
	hpX := barX + (barW-hpW)/2
	hpY := barY + (barH-12)/2
	s.text.DrawTextOutline(info.HPText, hpX, hpY, 0.97, 0.95, 0.90, 1, 0, 0, 0, 0.95, proj)
}
