// 本文件实现好友面板的开关、列表选择和管理操作。
package main

import "fmt"

const (
	friendListX = 12
	friendListY = 42
	friendRowH  = 20
	friendRows  = 12
)

// toggleFriend 由键盘、底栏和关闭按钮共用，开窗时刷新好友数据。
func (s *PlayScene) toggleFriend() {
	s.State.ShowFriend = !s.State.ShowFriend
	s.hudFriend.Visible = s.State.ShowFriend
	if s.State.ShowFriend {
		s.friendSelected = ""
		s.friendPage = 0
		s.hudFriend.RaiseToTop()
		if s.sendQueryFriends != nil {
			s.sendQueryFriends()
		}
	}
}

// buildFriendPanel 构建独立面板，绘制与行命中共用列表尺寸。
func (s *PlayScene) buildFriendPanel() {
	friend := NewUIControl("DFrdFriendDlg", KindWindow)
	friend.Floating = true
	friend.Width, friend.Height = 300, 340
	friend.Left, friend.Top = ScreenWidth-friend.Width-20, 50
	friend.Visible = false
	friend.OnDirectPaint = s.paintFriendPanel
	friend.OnClick = func(c *UIControl, x, y int) {
		x, y = x-c.Left, y-c.Top
		if x < friendListX || x >= c.Width-friendListX || y < friendListY || y >= friendListY+friendRows*friendRowH {
			return
		}
		s.friendSelected = ""
		if i := s.friendPage*friendRows + (y-friendListY)/friendRowH; i < len(s.State.Friends) {
			s.friendSelected = s.State.Friends[i].Name
		}
	}
	s.ui.Root.AddChild(friend)
	s.hudFriend = friend

	buttons := []struct {
		name, label string
		x, y, width int
		click       func()
	}{
		{"DFrdClose", "×", 264, 8, 24, s.toggleFriend},
		{"DFrdAdd", "添加", 12, 304, 56, func() {
			ShowInput(s, "输入要添加的好友名字", func(ok bool, text string) {
				if ok && text != "" && s.sendAddFriend != nil {
					s.sendAddFriend(text)
				}
			})
		}},
		{"DFrdDel", "删除", 76, 304, 56, func() {
			if s.friendSelected != "" && s.sendDelFriend != nil {
				s.sendDelFriend(s.friendSelected)
			}
		}},
		{"DFrdPrev", "上页", 176, 304, 52, func() {
			if s.friendPage > 0 {
				s.friendPage--
				s.friendSelected = ""
			}
		}},
		{"DFrdNext", "下页", 236, 304, 52, func() {
			if (s.friendPage+1)*friendRows < len(s.State.Friends) {
				s.friendPage++
				s.friendSelected = ""
			}
		}},
	}
	for _, def := range buttons {
		btn := NewUIControl(def.name, KindButton)
		btn.Left, btn.Top, btn.Width, btn.Height = def.x, def.y, def.width, 24
		btn.OnDirectPaint = func(c *UIControl, proj [16]float32) {
			x, y := float32(c.AbsX()), float32(c.AbsY())
			shade := float32(0.22)
			if c.Downed {
				shade = 0.13
			}
			s.gl.DrawQuadColor(x, y, float32(c.Width), float32(c.Height), shade, shade, shade, 1, proj)
			if s.text != nil {
				labelX := x + float32(c.Width-s.text.MeasureText(def.label))/2
				s.text.DrawText(def.label, labelX, y+6, 1, 1, 0.85, 1, proj)
			}
		}
		btn.OnClick = func(c *UIControl, x, y int) { def.click() }
		friend.AddChild(btn)
	}
}

// paintFriendPanel 绘制当前页、在线状态和选中项。
func (s *PlayScene) paintFriendPanel(c *UIControl, proj [16]float32) {
	x, y := float32(c.AbsX()), float32(c.AbsY())
	w, h := float32(c.Width), float32(c.Height)
	s.gl.DrawQuadColor(x, y, w, h, 0.38, 0.34, 0.26, 1, proj)
	s.gl.DrawQuadColor(x+1, y+1, w-2, h-2, 0.10, 0.09, 0.08, 1, proj)
	if s.text == nil {
		return
	}
	listX, listY := x+friendListX, y+friendListY
	s.text.DrawText("好友列表", listX, y+14, 1, 1, 0.6, 1, proj)
	friends := s.State.Friends
	start := s.friendPage * friendRows
	for i, f := range friends[start:min(start+friendRows, len(friends))] {
		rowY := listY + float32(i*friendRowH)
		r, g, b := float32(0.65), float32(0.65), float32(0.65)
		status := "离线"
		if f.Online {
			r, g, b = 0.2, 1, 0.2
			status = "在线"
		}
		if f.Name == s.friendSelected {
			s.gl.DrawQuadColor(listX, rowY, w-2*friendListX, friendRowH, 0.26, 0.25, 0.42, 1, proj)
		}
		s.text.DrawText(f.Name, listX+6, rowY+4, r, g, b, 1, proj)
		s.text.DrawText(status, x+w-55, rowY+4, r, g, b, 1, proj)
	}
	if len(friends) == 0 {
		s.text.DrawText("暂无好友", listX+6, listY+4, 0.65, 0.65, 0.65, 1, proj)
	}
	pages := max(1, (len(friends)+friendRows-1)/friendRows)
	s.text.DrawText(fmt.Sprintf("%d/%d", s.friendPage+1, pages), listX, y+285, 0.8, 0.8, 0.8, 1, proj)
}
