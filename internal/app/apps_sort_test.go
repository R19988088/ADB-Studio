package app

import (
	"testing"
	"time"

	"adbstudio/internal/adb"
)

func TestSortedAppList(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	apps := &appsState{
		list: []string{"com.zebra.tools", "com.android.app", "com.middle.notes"},
		meta: map[string]adb.AppMeta{
			"com.zebra.tools":  {SizeKB: 100, FirstInstall: now.AddDate(0, 0, -10)},
			"com.android.app":  {SizeKB: 500, FirstInstall: now.AddDate(0, 0, -1)},
			"com.middle.notes": {SizeKB: 50, FirstInstall: now.AddDate(0, 0, -30)},
		},
		sort:     appSortName,
		sortDesc: false,
	}
	if got := sortedAppList(apps); got[0] != "com.android.app" || got[2] != "com.zebra.tools" {
		t.Fatalf("name sort = %v", got)
	}

	apps.sort = appSortSize
	apps.sortDesc = true
	got := sortedAppList(apps)
	if got[0] != "com.android.app" || got[1] != "com.zebra.tools" || got[2] != "com.middle.notes" {
		t.Fatalf("size sort = %v", got)
	}

	apps.sort = appSortInstall
	if got := sortedAppList(apps); got[0] != "com.android.app" {
		t.Fatalf("install sort = %v", got)
	}

	delete(apps.meta, "com.android.app")
	got = sortedAppList(apps)
	if got[len(got)-1] != "com.android.app" {
		t.Fatalf("missing metadata should sort last: %v", got)
	}

	apps.meta["com.android.app"] = adb.AppMeta{SizeKB: 500, FirstInstall: now}
	apps.query = "zebra"
	if got := sortedAppList(apps); len(got) != 1 || got[0] != "com.zebra.tools" {
		t.Fatalf("query package = %v", got)
	}
	apps.query = "Notes"
	if got := sortedAppList(apps); len(got) != 1 || got[0] != "com.middle.notes" {
		t.Fatalf("query label = %v", got)
	}
}
