package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/app"
)

func main() {
	route := flag.String("route", "", "Klara's Lower Kurast review route")
	cast := flag.Bool("cast", false, "execute the selected trial after verification")
	walkthrough := flag.Bool("movement-only", false, "follow the saved Lower Kurast path with bounded teleport clicks")
	townWalk := flag.String("town-walk", "", "walk the supplied Kurast Docks egress and select Lower Kurast")
	restart := flag.Bool("restart", false, "restart Klara's offline Hell game once and stop at the spawn")
	cycle := flag.Bool("movement-cycle", false, "walk from town, visit the six chest approaches, and restart once")
	chest := flag.Bool("first-chest", false, "walk from town, open the first chest once, and observe nearby rune drops")
	remaining := flag.Bool("remaining-chests", false, "resume at open chest one and observe the next five")
	pickup := flag.Bool("amn-pickup", false, "pick up the observed Amn Rune beside chest six")
	docksRune := flag.String("docks-rune", "", "pick up one nearby ground rune of this code in Kurast Docks")
	stash := flag.Bool("stash-read", false, "inspect Klara's stash and Amn inventory without input")
	deposit := flag.Bool("amn-deposit", false, "return one Amn Rune to the active Runes tab")
	harvest := flag.Bool("harvest-once", false, "open all six chests, pick up observed runes, and restart once")
	harvestCapture := flag.String("harvest-capture", "", "use the marked chests from this manual capture with -harvest-once")
	players := flag.Int("players", 0, "set the offline player count (1–8) in town before each harvest")
	nextSpawn := flag.Bool("next-spawn", false, "with -harvest-once, return to the verified spawn after depositing runes")
	simulateMiss := flag.Bool("simulate-teleport-miss", false, "with -harvest-once, test recovery at the waypoint without casting")
	stashWalk := flag.Bool("stash-walk", false, "walk from the Kurast Docks spawn to the stash and open it once")
	selectRunes := flag.Bool("select-runes", false, "select and verify the Runes tab from the open Basic stash")
	stashRune := flag.String("stash-rune", "", "with -stash-walk or -amn-deposit, deposit one inventory rune with this exact code")
	healOnly := flag.Bool("heal-only", false, "walk to Ormus if injured and stop after full life is verified")
	offline := flag.Bool("offline", false, "confirm the active game is offline")
	flag.Parse()
	if *route == "" || flag.NArg() != 0 || (*cast && !*offline) || (*harvestCapture != "" && !*harvest) ||
		(*players != 0 && (!*harvest || *players < 1 || *players > 8)) ||
		(*walkthrough && *townWalk != "") || (*restart && (*walkthrough || *townWalk != "")) ||
		((*cycle || *chest) && (*townWalk == "" || *restart || *walkthrough)) || (*cycle && *chest) ||
		((*remaining || *pickup || *deposit) && (*townWalk != "" || *walkthrough || *restart)) ||
		(*remaining && *pickup) || (*deposit && (*remaining || *pickup || *stash)) ||
		(*stash && (*cast || *townWalk != "" || *restart || *walkthrough || *remaining || *pickup)) ||
		(*harvest && (*townWalk == "" || *cycle || *chest || *remaining || *pickup || *deposit)) ||
		(*stashWalk && (*townWalk == "" || *harvest || *cycle || *chest || *remaining || *pickup || *deposit || *stash)) ||
		(*selectRunes && (*townWalk != "" || *restart || *walkthrough || *remaining || *pickup || *deposit || *stash)) ||
		(*stashRune != "" && !*stashWalk && !*deposit) || ((*simulateMiss || *nextSpawn) && !*harvest) ||
		(*docksRune != "" && (*townWalk != "" || *walkthrough || *restart || *remaining || *pickup || *stash || *deposit || *selectRunes)) ||
		(*healOnly && (*townWalk == "" || *harvest || *cycle || *chest || *stashWalk)) {
		fmt.Fprintln(os.Stderr, "Specify -route. A live trial requires -cast -offline. Use -town-walk with either -movement-cycle or -first-chest.")
		os.Exit(2)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := app.RunKlaraTeleportTrial(ctx, slog.Default(), *route, *townWalk, *stashRune, *docksRune, *harvestCapture, *players, *cast, *walkthrough, *restart, *cycle, *chest, *remaining, *pickup, *stash, *deposit, *harvest, *stashWalk, *selectRunes, *healOnly, *simulateMiss, *nextSpawn); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
