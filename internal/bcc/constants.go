package bcc

import "github.com/snmp161/melisa/internal/report"

const (
	categoryCPU        = report.CategoryCPU
	categoryDisk       = report.CategoryDisk
	categoryMemory     = report.CategoryMemory
	categoryNetwork    = report.CategoryNetwork
	categoryProcess    = report.CategoryProcess
	categoryStacktrace = report.CategoryStacktrace
)

const (
	toolBiosnoop       = "biosnoop"
	toolTCPConnlat     = "tcpconnlat"
	toolTCPRetrans     = "tcpretrans"
	toolGethostlatency = "gethostlatency"
	toolTCPDrop        = "tcpdrop"
	toolProfile        = "profile"
	toolOffCPUTime     = "offcputime"
	toolCachestat      = "cachestat"
	toolSkbdrop        = "skbdrop"
	toolMemleak        = "memleak"
	toolTCPStates      = "tcpstates"
	toolTCPLife        = "tcplife"
	toolWakeuptime     = "wakeuptime"
	toolOffwaketime    = "offwaketime"
	toolBiostacks      = "biostacks"
	toolStackcount     = "stackcount"
	toolBiotop         = "biotop"
	toolFunccount      = "funccount"
)
