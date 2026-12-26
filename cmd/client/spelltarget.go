package main

func (s *PlayScene) clearSpellLock() {
	s.spellTarget = nil
	s.pendingSpellLock = 0
	s.legacySpellHit = false
}

// confirmSpellLock 仅接受本次自动选怪的确认。手动换目标、Esc 和过图会取消等待。
func (s *PlayScene) confirmSpellLock(magID int, a *Actor) {
	if magID == 0 || magID != s.pendingSpellLock || !s.assistOptions.MagicLock {
		return
	}
	s.pendingSpellLock = 0
	s.legacySpellHit = false
	my := s.State.MySelf
	if my != nil && !my.Death && s.isValidLockedTarget(a) && a.Type == ActorMonster {
		s.spellTarget = a
	}
}

// castHotkeySpell 区分辅助技能和攻击技能，避免治疗或开盾时改变攻击锁定。
func (s *PlayScene) castHotkeySpell(magID, tx, ty int, pointed *Actor) {
	var id int32
	switch magID {
	case 2, 14, 15, 19, 29:
		if pointed != nil && pointed.Type == ActorHuman {
			tx, ty, id = pointed.CurrX, pointed.CurrY, pointed.RecogID
		}
	case 3, 4, 7, 8, 12, 17, 18, 21, 22, 24, 25, 26, 30, 31, 40, 41, 46, 48, 50, 55, 74:
		// 自身技能、剑法开关及地面火墙不需要选怪。
	default:
		if !s.isValidLockedTarget(pointed) {
			pointed = nil
		}
		if s.assistOptions.MagicLock {
			target := pointed
			if target == nil {
				for _, a := range []*Actor{s.targetCret, s.spellTarget} {
					if s.isValidLockedTarget(a) {
						target = a
						break
					}
				}
			}
			if target != nil && target != s.targetCret && s.targetCret != nil {
				// 指向另一只怪物施法时，同步停止对旧目标的近战追击。
				s.stopLockedMelee()
				s.targetCret = nil
			}
			s.clearSpellLock()
			if target == nil {
				s.pendingSpellLock = magID
			} else {
				s.spellTarget = target
				id = target.RecogID
			}
			magID |= spellLockFlag
		} else if pointed != nil && pointed.Type == ActorMonster {
			id = pointed.RecogID
		} else if a := s.targetCret; s.isValidLockedTarget(a) && a.Type == ActorMonster {
			id = a.RecogID
		}
		if pointed != nil {
			s.lastHitTarget = pointed
		}
	}
	s.sendSpell(magID, tx, ty, id)
}
