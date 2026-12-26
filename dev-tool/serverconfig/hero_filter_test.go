package main

import "testing"

func TestIsHeroStdItem(t *testing.T) {
	cases := []struct {
		name string
		item StdItem
		want bool
	}{
		{"hero skill book", StdItem{Idx: 363, Name: "英雄基本剑术", StdMode: 4, Shape: 0}, true},
		{"combo book", StdItem{Idx: 407, Name: "破魂斩", StdMode: 4, Shape: 99, AniCount: 98}, true},
		{"combo fire dragon", StdItem{Idx: 412, Name: "火龙气焰", StdMode: 4, Shape: 99, AniCount: 98}, true},
		{"normal fire dragon", StdItem{Idx: 671, Name: "火龙气焰", StdMode: 4, Shape: 1, AniCount: 0}, false},
		{"normal hero helmet", StdItem{Idx: 550, Name: "英雄头盔", StdMode: 15, Shape: 0}, false},
		{"normal skill book", StdItem{Idx: 1, Name: "火球术", StdMode: 4, Shape: 1}, false},
	}
	for _, tc := range cases {
		if got := isHeroStdItem(tc.item); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestHeroFilterHelpers(t *testing.T) {
	if !isHeroMagic(MagicDef{MagID: 1, MagName: "英雄火球术"}) {
		t.Error("expected hero magic to be filtered")
	}
	if isHeroMagic(MagicDef{MagID: 1012, MagName: "火龙气焰"}) {
		t.Error("expected normal 火龙气焰 magic to be kept")
	}

	if !isHeroNamedEntry("英雄刺杀剑术") || !isHeroNamedEntry("破魂斩") {
		t.Error("expected hero book and combo book names to be filtered")
	}
	if isHeroNamedEntry("英雄头盔") || isHeroNamedEntry("火龙气焰") {
		t.Error("expected 英雄头盔 and 火龙气焰 to be kept")
	}

	if !isHeroStringKey("AddToHeroBagFail") || !isHeroStringKey("NotHero") || isHeroStringKey("ClientSoftVersionError") {
		t.Error("unexpected isHeroStringKey result")
	}

	if !isHeroMerchant("英雄使者", "英雄使者") || isHeroMerchant("5Bichon_bookstore1", "书店老板") {
		t.Error("unexpected isHeroMerchant result")
	}
	if !isHeroNpcScript("英雄使者-0.txt") || isHeroNpcScript("9Bsender-0.txt") {
		t.Error("unexpected isHeroNpcScript result")
	}
}
