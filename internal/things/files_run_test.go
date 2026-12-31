package things_test

import (
	"docket/internal/log"
	"docket/internal/logline"
)

// everyAction is a run that uses every action and leaves no card unsettled. s1
// and s2 are sessions docket did not start; s2's answer is not picked up. s3, s4,
// s5 and s9 run in tabs docket started, as s6 did until s7 replaced it. s8 is
// removed. s10 to s13 are sessions docket did not start: s10 is idle since the
// second of its states, docket was turned off in s11 while idle, s12 ended and
// is idle again, and s13 was removed and goes on saying it is idle. s14 has a
// name, and is idle with its message and its prompt in different rows; s2 has a
// name too. Its last lines put two entries on the feed, of which f1 is read,
// log what a bead took and what a session did, set the scheduler's number of slots and hand in the
// branches fonts and cart, of which fonts lands, and menu, which comes back.
func everyAction() []log.Line {
	return timed(numbered(append(everyActionBeforeTrends(), costed("al-1", "2026-12-01T09:00:00Z"),
		line(0, "", logline.ActionTranscriptsCost, transcriptsOfTheShop),
		line(0, "p1", "scheduler.slots", `{"slots":3}`), handingIn(0, "s1", "fonts"), handingIn(0, "s2", "cart"),
		landedAt(0, "s1", "fonts"), finishing(0, "s1", "fonts", "b8", "fonts landed"),
		handingIn(0, "s1", "menu"), returning(0, "s1", "menu", "b9", "menu is gone"))...)...)
}

// transcriptsOfTheShop is the data of a transcripts.cost line.
const transcriptsOfTheShop = `{"project":"/work/shop","transcripts":[` +
	`{"id":"s1","session":"s1","bead":"","role":"main","description":"","startedAt":"2026-12-02T08:00:00Z","endedAt":"2026-12-02T08:05:00Z",` +
	`"turns":3,"workingMinutes":5,"size":900,"days":[{"day":"2026-12-02","newInput":10,"writtenInput":40,"cachedInput":200,"output":30}],"purpose":"build"},` +
	`{"id":"a1","session":"s1","bead":"al-1","role":"implementer","description":"Build al-1","startedAt":"2026-12-02T08:01:00Z",` +
	`"endedAt":"2026-12-02T08:03:00Z","turns":1,"workingMinutes":2,"size":300,` +
	`"days":[{"day":"2026-12-02","newInput":1,"writtenInput":2,"cachedInput":3,"output":4}]}]}`

// everyActionBeforeTrends is everyAction as it was before docket logged what
// beads took: what testdata/two-days/one was written from.
func everyActionBeforeTrends() []log.Line {
	return timed(numbered(append(beforeTheFeed(),
		posting(0, "s1", "f1", "", "Landed shop-12 on main"),
		posting(0, "s2", "f2", "Fix fonts", "Landed shop-13 on main"),
		reading(0, "f1"),
	)...)...)
}

// beforeTheFeed is everyAction as it was before docket had a feed: what the
// state files of the formats 1 to 4 were written from.
func beforeTheFeed() []log.Line {
	return timed(numbered(
		line(0, "", log.ActionOpened, `{}`),
		line(0, "docket", logline.ActionKeys, `{"private":"abc"}`),
		line(0, "p1", logline.ActionNotifyOn, `{"host":"docket","endpoint":"https://push.example/a","p256dh":"p","auth":"a"}`),
		line(0, "p1", logline.ActionNotifyOff, `{"endpoint":"https://push.example/a"}`),
		line(0, "docket", logline.ActionForgotten, `{"endpoint":"https://push.example/a"}`),

		asked(0, "s1", "c1", "c2"),
		answered(0, "c1", "8080"),
		later(0, "c2"),
		undone(0, "c2"),
		sentWith(0, "s1", "b1", "c1", "8080", "a"),
		claimed(0, "s1", "b1"),
		withdrawn(0, "s1", `["c2"]`),
		said(0, "s1", `{"status":"busy","lastMessage":"Running"}`),
		said(0, "s1", `{"status":"waiting","waitingFor":"input needed","sameMessage":true}`),

		asked(0, "s2", "c3"),
		answered(0, "c3", "9090"),
		sentWith(0, "s2", "b2", "c3", "9090", "b"),
		ended(0, "s2"),

		opened(0, "p1", "dk-3"),
		linked(0, "s3", "dk-3"),
		requested(0, "s3"),
		typed(0, "s3"),
		asked(0, "s3", "c4"),
		calledOff(0, "s3", "c4"),
		withdrawn(0, "s3", `["c4"]`),
		requested(0, "s3"),
		plain(0, "s3", logline.ActionLandFailed),
		turnedOff(0, "s3"),
		said(0, "s3", `{"status":"waiting","waitingFor":"permission prompt","lastMessage":"May I?"}`),

		opened(0, "p1", "dk-4"),
		linked(0, "s4", "dk-4"),
		requested(0, "s4"),
		typed(0, "s4"),
		line(0, "s4", logline.ActionHandOffPasted, `{"block":"block:b1"}`),
		plain(0, "s4", logline.ActionHandOffAskedAgain),
		line(0, "s4", logline.ActionHandOffAskFailed, `{"error":"no tab"}`),
		complete(0, "s4", ""),
		closedByPage(0, "s4"),
		ended(0, "s4"),
		linked(0, "s4", "dk-4"),

		opened(0, "p1", "dk-5"),
		linked(0, "s5", "dk-5"),
		requested(0, "s5"),
		typed(0, "s5"),
		complete(0, "s5", "go on"),
		opening(0, "s5", "dk-55"),
		line(0, "s5", logline.ActionRestartFailed, `{"error":"no tab"}`),

		opened(0, "p1", "dk-6"),
		linked(0, "s6", "dk-6"),
		requested(0, "s6"),
		typed(0, "s6"),
		complete(0, "s6", "go on"),
		opening(0, "s6", "dk-7"),
		opened(0, "s6", "dk-7"),
		closedByDocket(0, "s6"),
		replacedBy(0, "s6", "dk-7"),
		ended(0, "s6"),
		linked(0, "s7", "dk-7"),

		asked(0, "s8", "c5"),
		removed(0, "s8"),

		opened(0, "p1", "dk-9"),
		linked(0, "s9", "dk-9"),
		requested(0, "s9"),
		typed(0, "s9"),

		said(0, "s10", `{"status":"busy","lastMessage":"Running","project":"/work/shop"}`),
		said(0, "s10", `{"status":"idle","sameMessage":true,"project":"/work/shop"}`),
		said(0, "s10", `{"status":"idle","lastMessage":"Done","project":"/work/shop"}`),
		said(0, "s10", `{"status":"idle","lastMessage":"Done again","project":"/work/shop"}`),

		said(0, "s11", `{"status":"idle","project":"/work/shop"}`),
		turnedOff(0, "s11"),

		asked(0, "s12", "c6"),
		withdrawn(0, "s12", `["c6"]`),
		ended(0, "s12"),
		said(0, "s12", `{"status":"idle","project":"/work/shop"}`),

		said(0, "s13", `{"status":"idle","project":"/work/shop"}`),
		removed(0, "s13"),
		said(0, "s13", `{"status":"idle","project":"/work/shop"}`),

		said(0, "s14", `{"status":"busy","lastMessage":"Done","lastPrompt":"Make it red","project":"/work/shop"}`),
		said(0, "s14", `{"status":"idle","sameMessage":true,"lastPrompt":"Make it blue","project":"/work/shop"}`),
		called(0, "s14", "Fix colours"),
		called(0, "s2", "Fix fonts"),

		reportFiled(0, "r1"),
		reportFiled(0, "r2"),
		status(0, "dk-1", "working"),
		line(0, "p1", logline.ActionFileOpened, `{"path":"/work/shop/a.go"}`),
		prioritized(0),
	)...)
}

// nextDay is the file after that of everyAction, from the line after its last.
// It takes out what is over with, and changes what it kept. s8 and s13, both
// removed, leave, and s8 then asks again. It reads an entry of its own, so that
// it follows beforeTheFeed too. Its last line logs the bead of everyAction
// closed again.
func nextDay() []log.Line {
	lines := append(nextDayBeforeTrends(),
		line(0, "scheduler", logline.ActionSchedulerDefined, `{"epic":"dk-2"}`),
		costed("al-1", "2026-12-02T09:00:00Z"),
		notedOfTheTab(0, "s2", "f30"),
		line(0, "s2", logline.ActionFeedSettled, `{"id":"f30"}`),
		notedOfTheTab(0, "s2", "f31"))
	for i := range lines {
		lines[i].Seq = len(everyAction()) + 1 + i
	}
	return timed(lines...)
}

// notedOfTheTab is docket putting its entry about a tab of the session on the
// feed, under the id.
func notedOfTheTab(seq int, session, id string) log.Line {
	return line(seq, session, logline.ActionFeedNoted, `{"event":"tab-open","id":"`+id+`","project":"/work/shop","name":"Fix fonts",`+
		`"title":"The tab of Fix fonts is still open","text":"The session is done."}`)
}

// costed is docket logging what a bead took.
func costed(id, closedAt string) log.Line {
	return line(0, "", logline.ActionBeadCost, `{"project":"/work/shop","bead":"`+id+`","title":"Count","type":"task","closedAt":"`+closedAt+`",`+
		`"deliveryMinutes":null,"workingMinutes":3,"models":{"opus":{"outputTokens":7,"freshInputTokens":1,"cachedInputTokens":1}},`+
		`"roles":[{"role":"main","runs":1,"workingMinutes":3,"purposes":[],"models":{"opus":{"outputTokens":7,"freshInputTokens":1,"cachedInputTokens":1}}}]}`)
}

// costedInTwoRoles is costed with a delivery time and the work of two roles.
func costedInTwoRoles(id, closedAt string) log.Line {
	return line(0, "", logline.ActionBeadCost, `{"project":"/work/blog","bead":"`+id+`","title":"Fonts","type":"feature","closedAt":"`+closedAt+`",`+
		`"deliveryMinutes":60,"workingMinutes":9,"models":{"opus":{"outputTokens":7,"freshInputTokens":1,"cachedInputTokens":1},"sonnet":{"outputTokens":5,"freshInputTokens":1,"cachedInputTokens":1}},`+
		`"roles":[{"role":"main","runs":1,"workingMinutes":3,"purposes":[],"models":{"opus":{"outputTokens":7,"freshInputTokens":1,"cachedInputTokens":1}}},`+
		`{"role":"bjornstack:green","runs":2,"workingMinutes":6,"purposes":["Make be-1 pass"],"models":{"sonnet":{"outputTokens":5,"freshInputTokens":1,"cachedInputTokens":1}}}]}`)
}

// nextDayBeforeTrends is what testdata/two-days/two was written from, after
// everyActionBeforeTrends.
func nextDayBeforeTrends() []log.Line {
	lines := []log.Line{
		line(0, "", log.ActionOpened, `{}`),
		line(0, "", logline.ActionReviewed, `{"id":"r1"}`),
		plain(0, "s1", logline.ActionSessionLeft),
		plain(0, "s4", logline.ActionSessionLeft),
		plain(0, "s6", logline.ActionSessionLeft),
		leftRemoved(0, "s8"),
		plain(0, "s12", logline.ActionSessionLeft),
		leftRemoved(0, "s13"),
		// Two runs, the first of s9, whose successor is opened below, and one of
		// them leaving.
		line(0, "p1", logline.ActionSchedulerSwitched, `{"on":true}`),
		line(0, "scheduler", logline.ActionSchedulerStarted, `{"epic":"dk-2","title":"Phone app","project":"/work/shop","token":"dk-30","window":"window:w3","session":"s9"}`),
		line(0, "scheduler", logline.ActionSchedulerStarted, `{"epic":"dk-8","title":"Fonts","project":"/work/shop","token":"dk-31","window":"window:w4","session":"s1"}`),
		line(0, "scheduler", "scheduler.left", `{"epic":"dk-8"}`),
		line(0, "", logline.ActionUnitLeft, `{"project":"/work/shop","unit":"dk-1"}`),
		line(0, "", logline.ActionProjectKnown, `{"dir":"/work/blog"}`),

		changed(asked(0, "s2", "c7", "c8"), "k7"),
		changed(answered(0, "c7", "8080"), "k8"),
		claimed(0, "s2", "b2"),
		sentWith(0, "s2", "b3", "c7", "8080", "a"),
		removedCards(0, "s2", `["c8"]`),
		asked(0, "s7", "c9"),
		answered(0, "c9", "Port 1"),
		answered(0, "c9", "Port 2"),
		undone(0, "c9"),
		sentWith(0, "s7", "b4", "c9", "Port 1", "Port 1"),
		complete(0, "s9", "go on"),
		opening(0, "s9", "dk-10"),
		opened(0, "s9", "dk-10"),
		closedByDocket(0, "s9"),
		replacedBy(0, "s9", "dk-10"),
		linked(0, "s15", "dk-10"),
		// A message never picked up, one claimed and one dropped by a removal.
		changed(messaged(0, "s14", "b5", "Continue"), "k9"),
		messaged(0, "s3", "b6", "Carry on"),
		claimedMessage(0, "s3", "b6"),
		messaged(0, "s10", "b7", "Stop there"),
		removed(0, "s10"),
		removed(0, "s5"),
		said(0, "s14", `{"status":"waiting","waitingFor":"input needed","sameMessage":true,"samePrompt":true,"project":"/work/shop"}`),
		reportFiled(0, "r3"),
		// r2's bead closes, r3 stays in one, and an older report is put in one.
		line(0, "", logline.ActionReviewed, `{"id":"r2","bead":"dk-abc1"}`),
		line(0, "", logline.ActionReportClosed, `{"id":"r2","bead":"dk-abc1"}`),
		line(0, "", logline.ActionReviewed, `{"id":"r3","bead":"dk-abc2"}`),
		line(0, "", logline.ActionReportRecovered, `{"id":"r9","at":"2026-12-01T09:00:00Z","text":"Older","bead":"dk-abc3"}`),
		line(0, "", logline.ActionReportsRecovered, `{}`),
		status(0, "dk-2", "blocked"),
		line(0, "scheduler", logline.ActionSchedulerPasted, `{"epic":"dk-2","block":"block:b1","text":"continue"}`),
		line(0, "scheduler", logline.ActionSchedulerNudged, `{"epic":"dk-2","token":"dk-30"}`),
		line(0, "scheduler", logline.ActionSchedulerEnded, `{"epic":"dk-2","why":"tab gone"}`),
		asked(0, "s16", "c10"),
		later(0, "c10"),

		requested(0, "s7"),
		typed(0, "s7"),
		complete(0, "s7", ""),
		line(0, "s7", logline.ActionCloseFailed, `{"error":"rex could not close the tab: no server running"}`),
		requested(0, "s15"),
		typed(0, "s15"),
		said(0, "s15", `{"status":"busy","lastPrompt":"Keep the tab open","project":"/work/shop"}`),
		line(0, "s15", "session.close-left", `{}`),
		asked(0, "s8", "c11"),
		// A rename not yet run, and one the session has run.
		renamed(0, "s14", "k10", "Dark theme"),
		renamed(0, "s2", "k11", "Port talk"),
		renameSettled(0, "s2", "k11"),

		posting(0, "s2", "f3", "Fix fonts", "Landed shop-14 on main"),
		posting(0, "s7", "f4", "", "Landed shop-15 on main"),
		reading(0, "f3"),
	}
	for i := range lines {
		lines[i].Seq = len(everyActionBeforeTrends()) + 1 + i
	}
	return timed(lines...)
}
