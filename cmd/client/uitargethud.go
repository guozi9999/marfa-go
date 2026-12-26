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
	targetHUDHeight = 16
)

var targetHUDGreen = [4]float32{0.35, 0.95, 0.35, 1}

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

// targetHUDVisible 判断左上角锁定目标信息是否应显示。
func (s *PlayScene) targetHUDVisible() bool {
	return s != nil && !s.assistOptions.HideTargetHUD && s.lockedTargetActor() != nil
}

// formatTargetHUDLine 返回单行展示文本：怪物名称 + 血量，不含坐标与换行。
func formatTargetHUDLine(info targetHUDInfo) string {
	return info.Name + " " + info.HPText
}

// renderTargetHUD 在游戏画面左上角以绿色单行纯文字绘制当前锁定目标的名称和血量。
func (s *PlayScene) renderTargetHUD(proj [16]float32) {
	if s.text == nil || !s.targetHUDVisible() {
		return
	}
	info, ok := s.buildTargetHUDInfo()
	if !ok {
		return
	}
	line := formatTargetHUDLine(info)
	s.text.DrawTextOutline(line, float32(targetHUDLeft), float32(targetHUDTop),
		targetHUDGreen[0], targetHUDGreen[1], targetHUDGreen[2], targetHUDGreen[3], 0, 0, 0, 0.95, proj)
}
