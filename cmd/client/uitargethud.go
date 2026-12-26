// 本文件在游戏画面左上角以纯文字形式绘制当前锁定目标的信息与血量。
package main

import (
	"fmt"
	"strings"

	"github.com/guozi9999/marfago/internal/protocol"
)

const (
	targetHUDLeft   = 14
	targetHUDTop    = 10
	targetHUDLineH  = 16
	targetHUDHeight = 32
)

// targetHUDInfo 描述左上角锁定目标纯文字展示的数据快照。
type targetHUDInfo struct {
	Actor     *Actor
	Name      string
	Tag       string // 怪物 / 玩家 / 魔锁 / 挂机 / 命中
	Coord     string // 坐标 X:Y
	Statuses  []targetStatusTag
	HP        int
	MaxHP     int
	Ratio     float32
	HPText    string
	NameColor [4]float32
}

type targetStatusTag struct {
	Label string
	Color [4]float32
}

// isValidLockedTarget 判断目标是否仍处于可锁定展示的存活视野内状态。
func (s *PlayScene) isValidLockedTarget(a *Actor) bool {
	return a != nil && a != s.State.MySelf && !a.Death && !a.Burrowed &&
		a.Type != ActorNPC && s.State.Actors.Get(a.RecogID) == a
}

// lockedTargetActor 返回当前有效的锁定目标。
// 优先级：显式点击/攻击锁定 > 魔法锁定 > 挂机自动锁定 > 技能/攻击命中目标。
func (s *PlayScene) lockedTargetActor() *Actor {
	if s == nil || s.State == nil || s.State.Actors == nil {
		return nil
	}
	for _, a := range []*Actor{s.targetCret, s.spellTarget, s.assistHunt.target, s.lastHitTarget} {
		if s.isValidLockedTarget(a) {
			return a
		}
	}
	return nil
}

// buildTargetHUDInfo 汇总锁定目标的纯文字显示内容、状态与血量信息。
func (s *PlayScene) buildTargetHUDInfo() (targetHUDInfo, bool) {
	a := s.lockedTargetActor()
	if a == nil {
		return targetHUDInfo{}, false
	}
	name := strings.TrimSpace(a.UserName)
	if name == "" {
		name = "未知目标"
	}

	tag := "目标"
	switch {
	case a == s.targetCret:
		if a.Type == ActorHuman {
			tag = "玩家"
		} else {
			tag = "怪物"
		}
	case a == s.spellTarget:
		tag = "魔锁"
	case a == s.assistHunt.target:
		tag = "挂机"
	case a == s.lastHitTarget:
		if a.Type == ActorHuman {
			tag = "玩家"
		} else {
			tag = "怪物"
		}
	}

	r, g, b := nameColorRGB(a.NameColor)
	if a.Type == ActorMonster && (a.NameColor == 0 || a.NameColor == 255) {
		r, g, b = 0.96, 0.88, 0.68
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
	hpText := "血量: 未知"
	if maxHP > 0 {
		clamped := clamp(hp, 0, maxHP)
		ratio = float32(clamped) / float32(maxHP)
		pct := clamped * 100 / maxHP
		if clamped > 0 && pct == 0 {
			pct = 1
		}
		hpText = fmt.Sprintf("血量: %d/%d (%d%%)", clamped, maxHP, pct)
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
	}, true
}

// renderTargetHUD 在游戏画面左上角仅以带描边的纯文字绘制当前锁定目标信息与血量。
func (s *PlayScene) renderTargetHUD(proj [16]float32) {
	if s.text == nil {
		return
	}
	info, ok := s.buildTargetHUDInfo()
	if !ok {
		return
	}

	x, y := float32(targetHUDLeft), float32(targetHUDTop)

	// 第一行：[标签] 名称 坐标 状态
	head := fmt.Sprintf("[%s] %s", info.Tag, info.Name)
	s.text.DrawTextOutline(head, x, y,
		info.NameColor[0], info.NameColor[1], info.NameColor[2], info.NameColor[3], 0, 0, 0, 0.95, proj)
	curX := x + s.text.RenderWidth(head) + 8
	s.text.DrawTextOutline(info.Coord, curX, y, 0.76, 0.74, 0.68, 1, 0, 0, 0, 0.95, proj)
	curX += s.text.RenderWidth(info.Coord) + 6
	for _, st := range info.Statuses {
		s.text.DrawTextOutline(st.Label, curX, y, st.Color[0], st.Color[1], st.Color[2], 1, 0, 0, 0, 0.95, proj)
		curX += s.text.RenderWidth(st.Label) + 5
	}

	// 第二行：血量数值与百分比（残血 <= 30% 时偏红提醒）
	hpColor := [4]float32{0.96, 0.93, 0.86, 1}
	if info.MaxHP > 0 && info.Ratio <= 0.30 {
		hpColor = [4]float32{1.0, 0.45, 0.40, 1}
	}
	s.text.DrawTextOutline(info.HPText, x, y+targetHUDLineH,
		hpColor[0], hpColor[1], hpColor[2], hpColor[3], 0, 0, 0, 0.95, proj)
}
