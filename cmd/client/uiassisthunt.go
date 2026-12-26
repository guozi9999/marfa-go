// 本文件负责挂机设置、目标筛选和挂机范围内的寻路。
package main

import (
	"fmt"
	"image"
	"strings"

	"github.com/guozi9999/marfago/internal/protocol"
)

// assistHunt 记录一次挂机的起点、地图、当前锁定目标和巡逻进度。
type assistHunt struct {
	active     bool
	melee      bool
	target     *Actor
	center     image.Point
	mapName    string
	nextStep   int64
	meleeUntil int64
	patrol     int
}

// buildAssistHunt 创建挂机启停、范围和筛怪选项。
func (s *PlayScene) buildAssistHunt(page *UIControl) {
	s.assistButton(page, "挂机启停", 12, 8, 153, 32, func() string {
		if s.assistHunt.active {
			return "停止挂机"
		}
		return "开始挂机"
	}, func() {
		s.toggleAssistHunt()
		if s.assistHunt.active {
			s.ui.CloseModal(s.combatAssist)
		}
	})
	for i, step := range []int{-1, 1} {
		s.assistButton(page, "调整挂机范围", 12+i*112, 51, 105, 29, func() string {
			return fmt.Sprintf("范围 %+d 格", step)
		}, func() {
			s.assistOptions.HuntRadius = max(3, min(16, s.assistOptions.HuntRadius+step))
			s.saveAssistSettings()
		})
	}
	s.assistButton(page, "筛选怪物", 12, 92, 136, 29, func() string { return "筛选怪物" }, func() {
		s.assistInput("输入怪物名称关键词，多个用逗号分隔", func(value string) {
			s.assistOptions.MonsterFilter = strings.ReplaceAll(value, "，", ",")
		})
	})
	page.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		if s.text == nil {
			return
		}
		x, y := float32(c.AbsX()), float32(c.AbsY())
		s.text.DrawText(fmt.Sprintf("%d 格", s.assistOptions.HuntRadius), x+241, y+58, 0.95, 0.84, 0.66, 1, proj)
		filter := []rune(s.assistOptions.MonsterFilter)
		label := "全部可攻击怪物"
		if len(filter) > 0 {
			label = string(filter[:min(14, len(filter))])
		}
		s.text.DrawText(label, x+159, y+99, 0.95, 0.84, 0.66, 1, proj)
		s.text.DrawText("以开始挂机的位置为中心，按 Ctrl+Alt+X 启停。", x+12, y+141, 0.79, 0.73, 0.62, 1, proj)
		s.text.DrawText("勾选「挂捡」的物品会在挂机时自动拾取。", x+12, y+166, 0.79, 0.73, 0.62, 1, proj)
	}
}

// toggleAssistHunt 以当前位置为中心开始挂机，或停止当前挂机。
func (s *PlayScene) toggleAssistHunt() {
	if s.assistHunt.active {
		s.stopAssistHunt()
		return
	}
	my := s.State.MySelf
	if my == nil || my.Death || my.OnHorse || s.mapData == nil || s.sendMove == nil || s.assistMap&4 != 0 || s.State.InDeal {
		s.AddSysMsg("当前状态无法开始挂机")
		return
	}
	s.stopLockedMelee()
	s.clearSpellLock()
	s.targetCret = nil
	s.targetX, s.targetY = -1, -1
	s.leftHeld, s.rightHeld, s.autoDig = false, false, false
	s.assistHunt = assistHunt{active: true, center: image.Pt(my.CurrX, my.CurrY), mapName: s.State.MapName}
	s.AddSysMsg("开始挂机")
}

// stopAssistHunt 停止挂机创建的移动和锁定攻击。
func (s *PlayScene) stopAssistHunt() {
	if s.assistHunt.active {
		s.assistHunt = assistHunt{}
		s.targetCret = nil
		s.stopLockedMelee()
		s.AddSysMsg("停止挂机")
	}
}

// updateAssistHunt 在可行动时优先打当前目标，其次拾取或巡逻。
func (s *PlayScene) updateAssistHunt(now int64) {
	hunt := &s.assistHunt
	if !hunt.active {
		return
	}
	my := s.State.MySelf
	if my == nil || my.Death || my.OnHorse || s.assistMap&4 != 0 || s.State.InDeal || hunt.mapName != s.State.MapName {
		s.stopAssistHunt()
		return
	}
	radius := s.assistOptions.HuntRadius
	start := image.Pt(my.CurrX, my.CurrY)
	if !huntContains(start, hunt.center, radius) {
		s.stopAssistHunt()
		return
	}
	if now < hunt.nextStep || !s.ServerAcceptNextAction() || s.ui.Modal != nil || !my.IsIdle() {
		return
	}
	hunt.nextStep = now + 250
	magID := 0
	switch s.State.Job {
	case 1:
		for _, id := range [...]int{45, 11, 44, 5, 1} {
			if s.learnedCombatSkill(id) {
				magID = id
				break
			}
		}
	case 2:
		if s.learnedCombatSkill(13) {
			for _, slot := range [...]int{protocol.UArmRingL, protocol.UBujuk} {
				item := s.State.UseItems[slot]
				if item == nil || item.Dura < 100 {
					continue
				}
				def := s.State.ItemDefs[int(item.WIndex)]
				if def != nil && def.StdMode == 25 && def.Shape == 5 {
					magID = 13
					break
				}
			}
		}
	}
	attackRange := 1
	ranged := magID != 0 && s.State.MP > 0 && s.sendSpell != nil && now >= hunt.meleeUntil
	if ranged {
		attackRange = 5
		if s.assistRange > 0 {
			attackRange = min(attackRange, s.assistRange)
		}
	} else if s.canLongHit && !(s.assistOptions.CloseFire && s.canFireHit) && s.State.UseItems[protocol.UWeapon] != nil {
		attackRange = 2
	}
	filters := strings.FieldsFunc(s.assistOptions.MonsterFilter, func(r rune) bool { return r == ',' })
	monsters := make(map[image.Point]*Actor)
	for _, a := range s.State.Actors.All() {
		pos := image.Pt(a.CurrX, a.CurrY)
		if a.Type != ActorMonster || a.Death || a.Burrowed || !s.shouldAttack(a) ||
			!huntContains(pos, hunt.center, radius) {
			continue
		}
		matches := len(filters) == 0
		for _, filter := range filters {
			matches = matches || strings.Contains(a.UserName, strings.TrimSpace(filter))
		}
		if prev := monsters[pos]; matches && (prev == nil || a.RecogID < prev.RecogID) {
			monsters[pos] = a
		}
	}
	var drops [2]map[image.Point]bool
	drops[0], drops[1] = make(map[image.Point]bool), make(map[image.Point]bool)
	for _, item := range s.groundItems {
		rule := s.effectiveAssistItemRule(item)
		pos := image.Pt(item.X, item.Y)
		if s.sendPickupItem != nil && rule.HuntPickup && now >= item.nextPickup && huntContains(pos, hunt.center, radius) {
			if rule.Priority {
				drops[0][pos] = true
			} else {
				drops[1][pos] = true
			}
		}
	}
	if drops[0][start] || drops[1][start] {
		hunt.melee = false
		s.targetCret = nil
		s.stopLockedMelee()
		return
	}
	type node struct{ pos, first image.Point }
	queue := []node{{pos: start, first: start}}
	seen := map[image.Point]bool{start: true}
	var found, hasDrop bool
	var target *Actor
	var step, dropStep image.Point
	for head := 0; head < len(queue); head++ {
		current := queue[head]
		if drops[0][current.pos] || (!hasDrop && drops[1][current.pos]) {
			dropStep, hasDrop = current.first, true
		}
		if !found {
			for pos, a := range monsters {
				dx, dy := absInt(pos.X-current.pos.X), absInt(pos.Y-current.pos.Y)
				dist := max(dx, dy)
				if dist > 0 && dist <= attackRange && (ranged || dist == 1 || dx == 0 || dy == 0 || dx == dy) &&
					(target == nil || a.RecogID < target.RecogID) {
					target = a
				}
			}
			if target != nil {
				step, found = current.first, true
			}
		}
		if drops[0][current.pos] || (hasDrop && len(drops[0]) == 0) || (found && len(drops[0])+len(drops[1]) == 0) {
			break
		}
		for dir := range 8 {
			dx, dy := dirOffset(dir)
			next := current.pos.Add(image.Pt(dx, dy))
			if seen[next] || !huntContains(next, hunt.center, radius) {
				continue
			}
			seen[next] = true
			if !s.CanWalk(next.X, next.Y) {
				continue
			}
			first := current.first
			if head == 0 {
				first = next
			}
			queue = append(queue, node{pos: next, first: first})
		}
	}
	s.targetCret = nil
	hunt.melee = false
	hunt.target = target
	if hasDrop {
		step, found = dropStep, true
	} else if target != nil && step == start {
		s.targetCret = target
		if ranged {
			s.stopLockedMelee()
			if now >= s.nextAutoSpell {
				s.nextAutoSpell = now + 900
				s.sendSpell(magID|0x8000, target.CurrX, target.CurrY, target.RecogID)
			}
		} else {
			hunt.melee = true
			s.attackTarget(target)
		}
		return
	} else if !found && len(queue) > 1 {
		dx, dy := dirOffset(hunt.patrol)
		waypoint := hunt.center.Add(image.Pt(dx*radius, dy*radius))
		best := queue[0]
		for _, entry := range queue[1:] {
			if absInt(entry.pos.X-waypoint.X)+absInt(entry.pos.Y-waypoint.Y) <
				absInt(best.pos.X-waypoint.X)+absInt(best.pos.Y-waypoint.Y) {
				best = entry
			}
		}
		step, found = best.first, best.pos != start
		if !found {
			hunt.patrol = (hunt.patrol + 1) % 8
		}
	}
	s.stopLockedMelee()
	if found && step != start {
		s.tryMoveStep(step.X, step.Y, false)
	}
}

// huntContains 判断位置是否在挂机中心的方形范围内。
func huntContains(pos, center image.Point, radius int) bool {
	return max(absInt(pos.X-center.X), absInt(pos.Y-center.Y)) <= radius
}
