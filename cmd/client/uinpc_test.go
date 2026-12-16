// 本文件验证 NPC 商店商品解析和购买交互。
package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/pyq0109/mirgo/internal/engine"
	"github.com/pyq0109/mirgo/internal/protocol"
)

// TestFitShopColumn 验证长商品名不会侵入价格和子菜单列。
func TestFitShopColumn(t *testing.T) {
	measure := func(value string) int { return len([]rune(value)) * 12 }
	if got := fitTextWidth("普通商品", 48, measure); got != "普通商品" {
		t.Fatalf("短商品名被错误裁剪: %q", got)
	}
	got := fitTextWidth("超级超长中文商品名称", 48, measure)
	if measure(got) > 48 || got == "超级超长中文商品名称" || !strings.HasSuffix(got, "…") {
		t.Fatalf("长商品名未在列宽内裁剪: %q", got)
	}
}

// TestParseGoodsText 验证 Delphi 商品列表文本解析
// （ClMain.pas:5565-5580 语义：每 4 段一组，名字/价格/库存任一为空终止）。
func TestParseGoodsText(t *testing.T) {
	goods := parseGoodsText("金创药(小量)/0/100/200/乌木剑/1/500/9/")
	if len(goods) != 2 {
		t.Fatalf("len = %d, want 2", len(goods))
	}
	g0 := goods[0]
	if g0.Name != "金创药(小量)" || g0.SubMenu != 0 || g0.Price != 100 || g0.Stock != 200 || g0.Grade != -1 {
		t.Errorf("goods[0] = %+v", g0)
	}
	g1 := goods[1]
	if g1.Name != "乌木剑" || g1.SubMenu != 1 || g1.Price != 500 || g1.Stock != 9 {
		t.Errorf("goods[1] = %+v", g1)
	}

	// 名字为空 → 立即终止（Delphi break 语义）
	if got := parseGoodsText("/0/100/200/"); len(got) != 0 {
		t.Errorf("empty-name: len = %d, want 0", len(got))
	}

	// 残缺尾部（不足 4 段）忽略
	if got := parseGoodsText("甲/0/10/5/乙/1"); len(got) != 1 {
		t.Errorf("truncated tail: len = %d, want 1", len(got))
	}

	// 价格为空 → 终止
	if got := parseGoodsText("甲/0//5/"); len(got) != 0 {
		t.Errorf("empty-price: len = %d, want 0", len(got))
	}

	// 空 body
	if got := parseGoodsText(""); len(got) != 0 {
		t.Errorf("empty body: len = %d, want 0", len(got))
	}
}

// TestBuyAfterOpeningDetail 验证浏览装备明细后可以立即成交。
func TestBuyAfterOpeningDetail(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.ShopNpcID = 7
	s.State.ShopGoods = parseGoodsText("乌木剑/1/100/9999/")
	s.menuIndex = 0
	requested := false
	s.sendGetDetailItem = func(id int32, offset int, name string) { requested = id == 7 && offset == 0 && name == "乌木剑" }
	s.buySelected()
	if !requested {
		t.Fatal("浏览装备未请求明细")
	}
	h := &NetHandler{playScene: s}
	var item protocol.ClientItem
	copy(item.S.Name[:], "乌木剑")
	item.DuraMax = 100
	h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMSendDetailGoodsList, 7, 1, 0, 0), protocol.EncodeBuffer(protocol.EncodeClientItem(&item))+"/", "")
	if len(s.State.ShopGoods) != 1 {
		t.Fatal("没有收到装备明细")
	}
	s.menuIndex = 0
	bought := false
	s.sendBuyItem = func(id int32, index int, name string) { bought = id == 7 && index == 0 && name == "乌木剑" }
	s.buySelected()
	if !bought {
		t.Fatal("装备明细刚打开时无法立即购买")
	}
}

// TestPurchasePotionWithOK 验证从商品列表选药后，点击可见 OK 边框也能发出购买。
func TestPurchasePotionWithOK(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	h := &NetHandler{playScene: s}
	h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMSendGoodsList, 7, 1, 0, 0), "金创药(小量)/0/100/200/", "")
	s.syncMerchantWindows()
	x, y := s.hudMenu.AbsX(), s.hudMenu.AbsY()
	click := func(dx, dy int) {
		s.OnMouse(float64(x+dx), float64(y+dy), 0, 1, 0)
		s.OnMouse(float64(x+dx), float64(y+dy), 0, 0, 0)
	}
	purchases := 0
	s.sendBuyItem = func(npcID int32, stock int, name string) {
		if npcID != 7 || stock != 200 || name != "金创药(小量)" {
			t.Fatalf("购买请求错误：商人=%d，库存=%d，物品=%q", npcID, stock, name)
		}
		purchases++
	}
	click(40, 38)
	click(235, 188)
	if purchases != 1 {
		t.Fatalf("点击可见的 OK 边框后发送了 %d 次购买请求，期望 1 次", purchases)
	}
}

// TestMerchantMenuClicks 验证商品行、翻页和两层红叉通过正常鼠标路由工作。
func TestMerchantMenuClicks(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.ShopGoods = make([]ShopItem, 15)
	s.State.ShopGoods[0] = ShopItem{Name: "蜡烛", Stock: 1}
	s.State.ShopGoods[1] = ShopItem{Name: "火把", Stock: 2}
	s.State.ShopNpcID = 7
	s.State.ShowNpcDialog, s.State.ShowShop = true, true
	s.menuIndex = -1
	s.syncMerchantWindows()

	click := func(x, y int) {
		t.Helper()
		if !s.ui.RouteMouseDown(x, y, 0) || !s.ui.RouteMouseUp(x, y, 0) {
			t.Fatalf("商店未消费点击 (%d,%d)", x, y)
		}
	}
	left, top := s.hudMenu.AbsX(), s.hudMenu.AbsY()
	if top != s.hudNpc.AbsY()+s.hudNpc.Height {
		t.Fatal("商品面板没有贴在对话框下方")
	}
	click(left+40, top+18)
	if s.menuIndex != -1 {
		t.Fatal("点击表头时选中了商品")
	}
	click(left+40, top+38)
	if s.menuIndex != 0 {
		t.Fatalf("点击第一行选中了 %d", s.menuIndex)
	}
	click(left+270, top+51)
	if s.menuIndex != 1 {
		t.Fatalf("点击第二行耐久列选中了 %d", s.menuIndex)
	}
	click(left+150, top+165)
	if s.menuIndex != 1 {
		t.Fatal("点击列表底部空白时修改了选择")
	}
	bought := false
	s.sendBuyItem = func(id int32, index int, name string) {
		bought = id == 7 && index == 2 && name == "火把"
	}
	click(left+235, top+178)
	if !bought {
		t.Fatal("确认购买未发送第二行的商品")
	}
	click(left+102, top+187)
	if s.menuTop != 9 || s.menuIndex != -1 {
		t.Fatal("翻页后没有清除上一页的选择")
	}
	click(left+40, top+38)
	if s.menuIndex != 9 {
		t.Fatalf("第二页第一行选中了 %d", s.menuIndex)
	}
	click(left+39, top+187)
	if s.menuTop != 0 {
		t.Fatal("点击左箭头外圈没有回到第一页")
	}
	s.State.ShopGoods = make([]ShopItem, 24)
	for i := 0; i < 2; i++ {
		s.OnMouse(float64(left+115), float64(top+187), 0, 1, 0)
		s.OnMouse(float64(left+115), float64(top+187), 0, 0, 0)
	}
	if s.menuTop != 18 {
		t.Fatalf("连续点击右箭头外圈后列表起点为 %d，期望 18", s.menuTop)
	}
	click(left+299, top+10)
	if !s.hudNpc.Visible || s.hudMenu.Visible || s.State.ShowShop {
		t.Fatal("下方红叉应只关闭商品列表")
	}
	s.State.ShowShop = true
	s.syncMerchantWindows()
	click(s.hudNpc.AbsX()+407, s.hudNpc.AbsY()+11)
	if s.hudNpc.Visible || s.hudMenu.Visible || s.State.ShowNpcDialog || s.State.ShowShop {
		t.Fatal("上方红叉应同时关闭对话框和商品列表")
	}
}

// TestStoragePanelsRouteBothActions 验证同一仓库界面能寄存和取回，关闭后不被列表消息重新打开。
func TestStoragePanelsRouteBothActions(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	h := &NetHandler{playScene: s}
	open := protocol.MakeDefaultMsg(protocol.SMSendUserStorageItem, 0, 0, 0, 0)
	list := protocol.MakeDefaultMsg(protocol.SMSaveItemList, 1, 0, 0, 0)
	body := make([]byte, 2+protocol.ItemInstanceSize)
	body[0] = 1
	protocol.PutItemInstance(body[2:], &protocol.UserItem{WIndex: 1, MakeIndex: 50, Dura: 2, DuraMax: 3})
	h.HandleMessage(open, "", "")
	h.HandleMessage(list, string(body), "")
	s.syncMerchantWindows()
	if !s.hudMenu.Visible || !s.hudSell.Visible || s.hudSell.Left < s.hudMenu.Left+s.hudMenu.Width {
		t.Fatal("仓库列表与寄存槽未并排显示")
	}
	click := func(c *UIControl, x, y int) {
		t.Helper()
		x, y = c.AbsX()+x, c.AbsY()+y
		if !s.ui.RouteMouseDown(x, y, 0) || !s.ui.RouteMouseUp(x, y, 0) {
			t.Fatalf("仓库未处理点击 (%d,%d)", x, y)
		}
	}
	var taken, stored int32
	s.sendTakeBackStorage = func(id int32) { taken = id }
	s.sendStorageItem = func(id int32) { stored = id }
	click(s.hudMenu, 40, 38)
	click(s.hudMenu, 235, 178)
	if taken != 50 || stored != 0 {
		t.Fatalf("列表确认取回错误，取回=%d，寄存=%d", taken, stored)
	}
	s.lastBuyTick = 0
	s.sellItem = &BagItem{MakeIndex: 51}
	click(s.hudSell, 97, 157)
	if taken != 50 || stored != 51 {
		t.Fatalf("槽位确认寄存错误，取回=%d，寄存=%d", taken, stored)
	}
	click(s.hudSell, 122, 10)
	h.HandleMessage(list, string(body), "")
	s.syncMerchantWindows()
	if s.State.ShowShop || s.hudMenu.Visible || s.hudSell.Visible {
		t.Fatal("关闭后收到仓库列表导致窗口重开")
	}
}

// TestMerchantWheelPaging 验证滚轮翻目录、请求明细，并保持末页位置。
func TestMerchantWheelPaging(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.ShowShop = true
	s.State.ShopNpcID = 7
	s.State.ShopGoods = make([]ShopItem, 15)
	s.syncMerchantWindows()
	s.mouseX, s.mouseY = float64(s.hudMenu.AbsX()+40), float64(s.hudMenu.AbsY()+38)
	s.menuIndex = 3
	s.OnScroll(0, -1)
	if s.menuTop != 9 || s.menuIndex != -1 {
		t.Fatalf("向下翻目录后起点和选择为 %d、%d", s.menuTop, s.menuIndex)
	}
	s.OnScroll(0, -1)
	if s.menuTop != 9 {
		t.Fatal("滚轮越过目录末页")
	}
	s.OnScroll(0, 1)
	if s.menuTop != 0 {
		t.Fatal("向上滚轮未返回目录首页")
	}

	s.State.ShopDetailMode = true
	s.State.ShopGoods = make([]ShopItem, 10)
	s.curDetailItem = "乌木剑"
	var offsets []int
	s.sendGetDetailItem = func(id int32, offset int, name string) {
		if id != 7 || name != s.curDetailItem {
			t.Fatalf("请求了错误的商人或商品 %d、%q", id, name)
		}
		offsets = append(offsets, offset)
	}
	s.OnScroll(0, -1)
	if len(offsets) != 1 || offsets[0] != 10 || s.State.ShopDetailTop != 0 {
		t.Fatalf("翻明细须请求偏移 10 并等待回包，实际 %v、%d", offsets, s.State.ShopDetailTop)
	}
	s.State.ShopDetailTop = 10
	s.State.ShopDetailLast = true
	s.OnScroll(0, -1)
	s.OnScroll(0, 1)
	if len(offsets) != 2 || offsets[1] != 0 {
		t.Fatalf("末页应只允许上翻，实际请求 %v", offsets)
	}
}

// TestMerchantDialogWrapAndPaging 验证富文本换行、翻页命中和 NPC 链接。
func TestMerchantDialogWrapAndPaging(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.hudNpc.Width = 2*npcTextX + 48 // 测试字宽为每字 12，正文区可容纳四字。
	s.hudNpc.Height = npcTextY + 3*npcLineH + 10
	s.parseNpcDialog(`<C>普通<查看详细信息/@detail>。\\末行`)
	want := [][]npcSegment{
		{{text: "普通"}, {text: "查看", tag: "@detail"}},
		{{text: "详细信息", tag: "@detail"}},
		{{text: "。"}},
		nil,
		{{text: "末行"}},
	}
	if len(s.npcLines) != len(want) {
		t.Fatalf("视觉行数为 %d，期望 %d", len(s.npcLines), len(want))
	}
	for i, row := range want {
		if !slices.Equal(s.npcLines[i], row) || s.npcLineCentered[i] != (i < 3) {
			t.Fatalf("第 %d 行分段或居中标记不符：%+v，居中=%v", i, s.npcLines[i], s.npcLineCentered[i])
		}
	}
	s.State.ShowNpcDialog = true
	s.syncMerchantWindows()
	s.mouseX, s.mouseY = float64(s.hudNpc.AbsX()+35), float64(s.hudNpc.AbsY()+40)
	s.OnScroll(0, -10)
	if s.npcPage != 0 {
		t.Fatalf("滚轮改变了对话页：%d", s.npcPage)
	}
	rows, pages, step := npcDialogPageLayout(s.hudNpc.Height, len(s.npcLines))
	if rows != 2 || pages != 3 || step != npcLineH {
		t.Fatalf("分页布局异常：每页 %d 行，共 %d 页，行距 %d", rows, pages, step)
	}
	x, y := s.hudNpc.AbsX()+npcTextX, s.hudNpc.AbsY()+npcTextY+rows*step
	var sent string
	s.sendMerchantSelect = func(_ int32, tag string) { sent = tag }
	for _, delta := range []int{1, 1, -1, -1} {
		wantPage := s.npcPage + delta
		s.npcClicks = []npcClickPoint{{x: x, y: y, w: 36, h: 14, pageDelta: delta}}
		s.npcClick(x, y)
		if s.npcPage != wantPage || sent != "" || len(s.npcClicks) != 0 {
			t.Fatalf("翻页结果异常：页=%d，发送标签=%q，命中区域=%v", s.npcPage, sent, s.npcClicks)
		}
	}
	s.npcPage = 2
	s.parseNpcDialog("<查看/@detail>")
	s.npcClicks = []npcClickPoint{{x: x, y: y, w: 24, h: 14, tag: s.npcLines[0][0].tag}}
	s.npcClick(x, y)
	if s.npcPage != 0 || sent != "@detail" {
		t.Fatalf("新对话未回到首页或链接未发送：页=%d，标签=%q", s.npcPage, sent)
	}
}

// TestNpcDialogClickDebounce 验证防连点不会拦截切换选项或新菜单上的点击。
func TestNpcDialogClickDebounce(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	h := &NetHandler{playScene: s}
	showMenu := func() {
		h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMMerchantSay, 7, 0, 0, 0), "商人/<买/@buy> <返回/@back>", "")
		s.syncMerchantWindows()
		x, y := s.hudNpc.AbsX()+npcTextX, s.hudNpc.AbsY()+npcTextY
		// 模拟绘制登记的链接区域，避免依赖 OpenGL 上下文。
		s.npcClicks = []npcClickPoint{
			{x: x, y: y, w: 12, h: 14, tag: "@buy"},
			{x: x + 24, y: y, w: 24, h: 14, tag: "@back"},
		}
	}
	var sent []string
	s.sendMerchantSelect = func(npcID int32, tag string) {
		if npcID != 7 {
			t.Fatalf("对话 NPC ID = %d，期望 7", npcID)
		}
		sent = append(sent, tag)
	}
	click := func(i int) {
		link := s.npcClicks[i]
		x, y := float64(link.x+1), float64(link.y+1)
		s.OnMouse(x, y, 0, 1, 0)
		s.OnMouse(x, y, 0, 0, 0)
	}

	showMenu()
	click(0)
	click(0)
	click(1)
	showMenu()
	click(1)
	want := []string{"@buy", "@back", "@back"}
	if !slices.Equal(sent, want) {
		t.Fatalf("发送的菜单选择 = %v，期望 %v", sent, want)
	}
}

// TestCoveredPanelsIgnoreWheel 验证前面的浮窗挡住商店和聊天区的滚轮。
func TestCoveredPanelsIgnoreWheel(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.ShowNpcDialog = true
	s.State.ShowShop = true
	s.State.ShopGoods = make([]ShopItem, 15)
	s.chatMessages = make([]ChatMessage, ViewChatLine+5)
	s.syncMerchantWindows()
	cover := NewUIControl("TestCover", KindWindow)
	cover.Width, cover.Height = 100, 50
	s.ui.Root.AddChild(cover)
	for _, tc := range []struct {
		name   string
		x, y   int
		wheel  float64
		offset *int
	}{
		{"商店", s.hudMenu.AbsX() + 40, s.hudMenu.AbsY() + 38, -1, &s.menuTop},
		{"聊天", chatBoardX + 20, chatBoardTop + 5, -1, &s.chatScroll},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cover.Left, cover.Top = tc.x-5, tc.y-5
			cover.Visible = true
			s.OnMouseMove(float64(tc.x), float64(tc.y))
			s.OnScroll(0, tc.wheel)
			if *tc.offset != 0 {
				t.Fatalf("后层窗口收到滚轮：%d", *tc.offset)
			}
			cover.Visible = false
			s.OnScroll(0, tc.wheel)
			if *tc.offset == 0 {
				t.Fatal("前层窗口关闭后未恢复滚轮")
			}
		})
	}
}
