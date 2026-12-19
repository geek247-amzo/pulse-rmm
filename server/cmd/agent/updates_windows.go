package main

import (
	"custom-rmm/inventory"
	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"runtime"
	"time"
)

// Read the local Windows Update cache through COM, without starting PowerShell.
func windowsUpdates() inventory.Category {
	result := make(chan inventory.Category, 1)
	go func() { result <- readUpdateCache() }()
	select {
	case c := <-result:
		return c
	case <-time.After(15 * time.Second):
		return inventory.Category{Source: "Windows Update cache", Status: "unavailable"}
	}
}

func readUpdateCache() (c inventory.Category) {
	c = inventory.Category{Source: "Windows Update cache", Status: "unavailable"}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
		return
	}
	defer ole.CoUninitialize()
	session, err := oleutil.CreateObject("Microsoft.Update.Session")
	if err != nil {
		return
	}
	defer session.Release()
	dispatch, err := session.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return
	}
	defer dispatch.Release()
	searcher, err := oleutil.CallMethod(dispatch, "CreateUpdateSearcher")
	if err != nil {
		return
	}
	defer searcher.Clear()
	if _, err = oleutil.PutProperty(searcher.ToIDispatch(), "Online", false); err != nil {
		return
	}
	found, err := oleutil.CallMethod(searcher.ToIDispatch(), "Search", "IsInstalled=0 and IsHidden=0")
	if err != nil {
		return
	}
	defer found.Clear()
	updates, err := oleutil.GetProperty(found.ToIDispatch(), "Updates")
	if err != nil {
		return
	}
	defer updates.Clear()
	count, err := oleutil.GetProperty(updates.ToIDispatch(), "Count")
	if err != nil {
		return
	}
	defer count.Clear()
	c.Status = "ok"
	for i := int64(0); i < count.Val; i++ {
		if i >= 4096 {
			c.Status = "partial"
			break
		}
		item, e := oleutil.GetProperty(updates.ToIDispatch(), "Item", int32(i))
		if e != nil {
			c.Status = "partial"
			continue
		}
		row := updateItem(item.ToIDispatch())
		item.Clear()
		if row.Name == "" {
			c.Status = "partial"
			continue
		}
		c.Items = append(c.Items, row)
	}
	return
}

func updateItem(d *ole.IDispatch) (row inventory.Item) {
	title, err := oleutil.GetProperty(d, "Title")
	if err != nil {
		return
	}
	defer title.Clear()
	row.Name = title.ToString()
	identity, err := oleutil.GetProperty(d, "Identity")
	if err != nil {
		return
	}
	defer identity.Clear()
	id, err := oleutil.GetProperty(identity.ToIDispatch(), "UpdateID")
	if err != nil {
		return
	}
	defer id.Clear()
	row.Value = id.ToString()
	return
}
