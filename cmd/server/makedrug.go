// 本文件加载制药配方，生成制药目录并结算制作请求。
package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/guozi9999/marfago/internal/log"
	"github.com/guozi9999/marfago/internal/netserver"
	"github.com/guozi9999/marfago/internal/protocol"
)

type DrugRecipe struct {
	Product   string         `json:"product"`
	Materials []DrugMaterial `json:"materials"`
	GoldCost  int            `json:"goldCost"`
}

type DrugMaterial struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

var drugRecipes map[string]*DrugRecipe // key: product item name

// LoadDrugRecipes 从 make_items.jsonc 加载制药配方。
func LoadDrugRecipes(configDir string) {
	drugRecipes = make(map[string]*DrugRecipe)
	path := filepath.Join(configDir, "items", "make_items.jsonc")
	data, err := os.ReadFile(path)
	if err != nil {
		log.Logf(log.LevelInfo, "MakeDrug", "no recipe file at %s, using gold-only mode", path)
		return
	}
	var raw struct {
		Recipes []DrugRecipe `json:"recipes"`
	}
	if err := parseJSONC(data, &raw); err != nil {
		log.Logf(log.LevelWarn, "MakeDrug", "failed to parse %s: %v", path, err)
		return
	}
	for i := range raw.Recipes {
		r := &raw.Recipes[i]
		if r.GoldCost <= 0 {
			r.GoldCost = 500
		}
		drugRecipes[r.Product] = r
	}
	log.Logf(log.LevelInfo, "MakeDrug", "loaded %d drug recipes from %s", len(drugRecipes), path)
}

// drugOffer 是药品屋目录中可制作的产品及对应价格。
type drugOffer struct {
	item   *ItemDef
	price  int
	recipe *DrugRecipe
}

// drugOffers 为目录显示和制药结算提供同一组产品与报价。
func (p *PlayObject) drugOffers() []drugOffer {
	if p.ItemDB == nil {
		return nil
	}
	offers := make([]drugOffer, 0, len(drugRecipes))
	for name, recipe := range drugRecipes {
		if item := p.ItemDB.GetByName(name); item != nil {
			offers = append(offers, drugOffer{item, recipe.GoldCost, recipe})
		}
	}
	if len(offers) > 0 {
		sort.Slice(offers, func(i, j int) bool { return offers[i].item.Name < offers[j].item.Name })
		return offers
	}
	price := p.Engine.Config.GetDrugBasePrice()
	for i := range p.ItemDB.Items {
		item := &p.ItemDB.Items[i]
		if item.StdMode <= 3 && item.Price > 0 {
			offers = append(offers, drugOffer{item: item, price: price})
			if len(offers) == 50 {
				break
			}
		}
	}
	return offers
}

// HandleMakeDrugItem 按目录报价检查金币和材料并制作物品。
func (p *PlayObject) HandleMakeDrugItem(msg SendMessage, server *netserver.TCPServer) {
	npc := p.CurrentNpc
	if npc == nil || !npc.CanMakeDrug || npc.ID != int32(msg.Param1) || !p.isNearNpc(npc) || p.ItemDB == nil {
		p.sendMakeDrugFail(server, 1)
		return
	}

	// Delphi SendMakeDrugItem（FState.pas:5045-5047）：body 携带物品名。
	name := strings.TrimSpace(msg.Msg)
	var offer drugOffer
	for _, candidate := range p.drugOffers() {
		if candidate.item.Name == name {
			offer = candidate
			break
		}
	}
	if offer.item == nil {
		p.sendMakeDrugFail(server, 1)
		return
	}

	if len(p.ItemList) >= p.Engine.Config.GetMaxBagSlots() {
		p.sendMakeDrugFail(server, 2)
		return
	}

	if p.Gold < offer.price {
		p.sendMakeDrugFail(server, 3)
		return
	}
	var materials []DrugMaterial
	if offer.recipe != nil {
		materials = offer.recipe.Materials
	}
	for _, mat := range materials {
		if p.countBagItem(mat.Name) < mat.Count {
			p.sendMakeDrugFail(server, 4)
			return
		}
	}
	// 消耗材料和金币
	for _, mat := range materials {
		p.removeBagItems(mat.Name, mat.Count)
	}
	p.Gold -= offer.price
	p.GiveItem(offer.item.Idx)
	p.RecalcAbilitys()
	p.SendBagItemsFull(server)
	p.sendWeightChanged(server)
	goldResp := protocol.MakeDefaultMsg(protocol.SMGoldChanged, int32(p.Gold), 0, 0, 0)
	server.Send(p.Session.ID, goldResp, "")
	p.sendMakeDrugSuccess(server)
}

func (p *PlayObject) countBagItem(name string) int {
	if p.ItemDB == nil {
		return 0
	}
	count := 0
	for _, item := range p.ItemList {
		def := p.ItemDB.GetByIdx(int(item.WIndex))
		if def != nil && def.Name == name {
			count++
		}
	}
	return count
}

func (p *PlayObject) removeBagItems(name string, count int) {
	if p.ItemDB == nil {
		return
	}
	removed := 0
	kept := p.ItemList[:0]
	for _, item := range p.ItemList {
		if removed < count {
			def := p.ItemDB.GetByIdx(int(item.WIndex))
			if def != nil && def.Name == name {
				removed++
				continue
			}
		}
		kept = append(kept, item)
	}
	p.ItemList = kept
}

func (p *PlayObject) sendMakeDrugSuccess(server *netserver.TCPServer) {
	// Delphi（ClMain.pas:4651-4656）：Recog=剩余金币。
	resp := protocol.MakeDefaultMsg(protocol.SMMakeDrugSuccess, int32(p.Gold), 0, 0, 0)
	server.Send(p.Session.ID, resp, "")
}

// sendMakeDrugFail Delphi 四档失败码（ClMain.pas:4657-4665）：
// 1=研制失败 2=发生了错误 3=金币不足 4=缺乏必需物品。
func (p *PlayObject) sendMakeDrugFail(server *netserver.TCPServer, code int) {
	resp := protocol.MakeDefaultMsg(protocol.SMMakeDrugFail, int32(code), 0, 0, 0)
	server.Send(p.Session.ID, resp, "")
}
