module Work.WorkSectionTest exposing (suite)

import Connection.SnapshotReads as SnapshotReads
import Dict
import Expect
import Fixtures exposing (card, emptyBoard)
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.Scroll as Scroll
import Main
import Page.BeadTitles as BeadTitles
import Page.Modals as Modals
import Page.Page as Page
import Sessions.IdleFixtures exposing (unitEnterEvent)
import Sessions.Removing as Removing
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, id, tag, text)
import TestPage exposing (apply, update, viewing)
import TestQuery exposing (dataPart, dataPiece, dataState)
import Threads.ThreadsFixtures exposing (onWork, planning, runningLoaded, session, sessionIn, unit, unitOf, workUnit)
import Time
import Work.WorkSection as WorkSection


suite : Test
suite =
    describe "WorkSection"
        [ test "the board's Work section is the work piece holding a project, a session and one unit piece per unit, in the board's order" <|
            \_ ->
                update (TestPage.boardLoaded { emptyBoard | units = [ workUnit "dk-1", workUnit "dk-2" ] }) onWork
                    |> viewing
                    |> Query.find [ dataPiece "work" ]
                    |> Expect.all
                        [ Query.has [ dataState "default", id "work" ]
                        , Query.findAll [ dataPiece "work-project" ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.equal 1)
                        , Query.find [ dataPiece "work-project" ] >> Query.find [ dataPart "name" ] >> Query.has [ exactText "/work/p" ]
                        , Query.find [ dataPiece "work-session" ] >> Query.find [ dataPart "label" ] >> Query.has [ exactText "no session" ]
                        , Query.findAll [ dataPiece "unit" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "unit" ] >> Query.index 0 >> Query.has [ dataState "working", text "dk-1" ]
                        , Query.findAll [ dataPiece "unit" ] >> Query.index 1 >> Query.has [ text "dk-2" ]
                        ]
        , test "the Work section groups units by project, then by the session their record names, labelled by its name" <|
            \_ ->
                update
                    (TestPage.boardLoaded
                        { emptyBoard
                            | units =
                                [ unitOf "dk-1" "docket" "s-1a2b3c4d5e" "Docket dispatch"
                                , unitOf "dk-2" "docket" "s-9f8e7d6c5b" ""
                                , unitOf "dk-3" "blog" "s-1a2b3c4d5e" "Docket dispatch"
                                ]
                        }
                    )
                    onWork
                    |> viewing
                    |> Query.find [ id "work" ]
                    |> Expect.all
                        [ Query.findAll [ dataPiece "work-project" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "work-project" ] >> Query.index 0 >> Query.find [ dataPart "name" ] >> Query.has [ exactText "blog" ]
                        , Query.findAll [ dataPiece "work-project" ] >> Query.index 1 >> Query.find [ dataPart "name" ] >> Query.has [ exactText "docket" ]
                        , Query.findAll [ dataPiece "work-project" ] >> Query.index 1 >> Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "work-session" ] >> Query.index 1 >> Query.find [ dataPart "label" ] >> Query.has [ exactText "Docket dispatch" ]
                        , Query.findAll [ dataPiece "work-session" ] >> Query.index 2 >> Query.find [ dataPart "label" ] >> Query.has [ exactText "s-9f8e7d" ]
                        ]
        , test "a session's line says how many of its open and parked asks wait on the owner" <|
            \_ ->
                update
                    (TestPage.boardLoaded
                        { emptyBoard
                            | units = [ unitOf "dk-1" "/work/p" "s1" "Docket dispatch" ]
                            , sessions = [ session [ card, { card | id = "c2", status = Later }, { card | id = "c3", status = Answered, answer = "8080" } ] ]
                        }
                    )
                    onWork
                    |> viewing
                    |> Query.find [ dataPiece "work-session" ]
                    |> Query.find [ dataPart "waiting" ]
                    |> Query.has [ exactText "2 threads waiting" ]
        , test "Work lists every running session in its project, with its status, threads, units and mark" <|
            \_ ->
                onWork
                    |> update (runningLoaded [ dispatching, planning, fixing ])
                    |> viewing
                    |> Query.find [ id "work" ]
                    |> Query.findAll [ dataPiece "work-project" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0
                            >> Expect.all
                                [ Query.find [ dataPart "name" ] >> Query.has [ exactText "docket" ]
                                , Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.equal 2)
                                , Query.findAll [ dataPiece "work-session" ]
                                    >> Query.index 0
                                    >> Expect.all
                                        [ Query.find [ dataPart "label" ] >> Query.has [ exactText "Docket dispatch" ]
                                        , Query.find [ dataPart "status" ] >> Query.has [ exactText "busy" ]
                                        , Query.findAll [ dataPiece "unit" ] >> Query.count (Expect.equal 1)
                                        , Query.hasNot [ exactText "without docket" ]
                                        ]
                                , Query.findAll [ dataPiece "work-session" ]
                                    >> Query.index 1
                                    >> Expect.all
                                        [ Query.find [ dataPart "label" ] >> Query.has [ exactText "Plan the backlog" ]
                                        , Query.find [ dataPart "status" ] >> Query.has [ exactText "idle" ]
                                        , Query.find [ dataPart "waiting" ] >> Query.has [ exactText "2 threads waiting" ]
                                        , Query.findAll [ dataPiece "unit" ] >> Query.count (Expect.equal 0)
                                        , Query.hasNot [ exactText "without docket" ]
                                        ]
                                ]
                        , Query.index 1
                            >> Expect.all
                                [ Query.find [ dataPart "name" ] >> Query.has [ exactText "shop" ]
                                , Query.find [ dataPart "label" ] >> Query.has [ exactText "Fix fonts" ]
                                , Query.find [ dataPart "status" ] >> Query.has [ exactText "idle" ]
                                , Query.find [ dataPart "no-docket" ] >> Query.has [ exactText "without docket" ]
                                ]
                        ]
        , test "a session waiting in its terminal marks its project's header and no other" <|
            \_ ->
                onWork
                    |> update (runningLoaded [ planning, { fixing | status = "waiting", waitingFor = "permission prompt" }, tidying ])
                    |> viewing
                    |> Query.findAll [ dataPiece "work-project" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.find [ dataPart "header" ] >> Query.has [ attribute (Html.Attributes.attribute "data-blocked" "false") ]
                        , Query.index 1 >> Query.find [ dataPart "header" ] >> Query.has [ attribute (Html.Attributes.attribute "data-blocked" "true") ]
                        ]
        , test "a board that differs only in the running sessions drops the ended one from Work" <|
            \_ ->
                onWork
                    |> update (runningLoaded [ planning, fixing ])
                    |> update (runningLoaded [ fixing ])
                    |> viewing
                    |> Query.find [ id "work" ]
                    |> Expect.all
                        [ Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.equal 2)
                        , Query.has [ text "Fix fonts" ]
                        , Query.hasNot [ text "Plan the backlog" ]
                        ]
        , test "a session removed on Threads keeps its Work line" <|
            \_ ->
                onWork
                    |> update (runningLoaded [ planning ])
                    |> update (Page.RemovingMsg (Removing.RemovePressed "s2"))
                    |> update (Page.RemovingMsg (Removing.RemoveConfirmed "s2"))
                    |> viewing
                    |> Query.findAll [ dataPiece "work-session", containing [ dataPart "label", exactText "Plan the backlog" ] ]
                    |> Query.count (Expect.equal 1)
        , describe "a unit's progress on the Work tab counts to the last board reply"
            (let
                at : Int -> Time.Posix
                at minutes =
                    -- minutes after 2026-12-26T00:00:00Z
                    Time.millisToPosix (1798243200000 + minutes * 60000)

                dispatch : Snapshot.Unit
                dispatch =
                    { unit | progress = Just { stories = 4, storiesDone = 1, lastStep = "dk-9.2", started = at (7 * 60), timedTo = at (10 * 60), worked = 7200, waited = 1500, storyTimes = [] } }

                dispatchLoaded : List Page.Msg
                dispatchLoaded =
                    [ Page.SnapshotReadsMsg (SnapshotReads.ClockRead 0)
                    , TestPage.boardLoaded { emptyBoard | units = [ dispatch ] }
                    ]
             in
             List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply (dispatchLoaded ++ row.msgs) onWork
                                |> viewing
                                |> Query.find [ id "work" ]
                                |> Query.find [ dataPart "progress" ]
                                |> Query.has [ exactText row.want ]
                )
                [ { name = "the first reply", msgs = [ Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (at (10 * 60 + 10))) ], want = "dk-9.2 · 1 of 4 stories done · 2 h 10 min worked · 25 min waiting on you · no estimate until the next story is done" }
                , { name = "a later reply of an unchanged board moves it on", msgs = [ Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (at (10 * 60 + 10))), Page.SnapshotReadsMsg SnapshotReads.BoardUnchanged, Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (at (10 * 60 + 20))) ], want = "dk-9.2 · 1 of 4 stories done · 2 h 20 min worked · 25 min waiting on you · no estimate until the next story is done" }
                , { name = "a tick with no reply does not", msgs = [ Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (at (10 * 60 + 10))), Page.SnapshotReadsMsg SnapshotReads.Tick ], want = "dk-9.2 · 1 of 4 stories done · 2 h 10 min worked · 25 min waiting on you · no estimate until the next story is done" }
                ]
            )
        , test "clicking a unit's line sends UnitToggled with its project and unit" <|
            \_ ->
                closedWorkOf unit
                    |> Query.find [ dataPiece "unit" ]
                    |> Query.find [ class "unit-line" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.WorkSectionMsg (WorkSection.UnitToggled "docket" "dk-9"))
        , test "clicking a unit's id sends BeadOpened with the id and the unit's project name" <|
            \_ ->
                update (TestPage.boardLoaded { emptyBoard | prefixes = [ "dk" ], units = [ unit ] }) onWork
                    |> viewing
                    |> Query.find [ id "work" ]
                    |> Query.find [ dataPiece "unit" ]
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ModalsMsg (Modals.BeadOpened "dk-9" "docket"))
        , test "pointing at a unit's id sends BeadHovered with the id, the unit's project name and the anchor" <|
            \_ ->
                workBeadLink
                    |> Event.simulate (Event.custom "mouseenter" unitEnterEvent)
                    |> Event.expect (Page.BeadTitlesMsg (BeadTitles.BeadHovered "dk-9" "docket" { left = 10, bottom = 36 }))
        , test "moving off a unit's id sends BeadHoverEnded" <|
            \_ ->
                workBeadLink
                    |> Event.simulate (Event.custom "mouseleave" (Encode.object []))
                    |> Event.expect (Page.BeadTitlesMsg BeadTitles.BeadHoverEnded)
        , test "a unit's details are hidden until its line is toggled, and hidden again by a second toggle" <|
            \_ ->
                let
                    toggled : Page.Msg
                    toggled =
                        Page.WorkSectionMsg (WorkSection.UnitToggled "docket" "dk-9")

                    detailsCount : Page.Model -> Expect.Expectation
                    detailsCount m =
                        viewing m |> Query.findAll [ dataPart "details" ] |> Query.count (Expect.equal 0)

                    openCount : Page.Model -> Expect.Expectation
                    openCount m =
                        viewing m |> Query.findAll [ dataPart "details" ] |> Query.count (Expect.equal 1)

                    withUnit : Page.Model
                    withUnit =
                        update (TestPage.boardLoaded { emptyBoard | units = [ unit ] }) onWork
                in
                Expect.all
                    [ detailsCount
                    , \m -> update toggled m |> openCount
                    , \m -> update toggled m |> update toggled |> detailsCount
                    ]
                    withUnit
        , test "toggling one unit leaves another's details hidden" <|
            \_ ->
                update (TestPage.boardLoaded { emptyBoard | units = [ unit, { unit | unit = "dk-10" } ] }) onWork
                    |> update (Page.WorkSectionMsg (WorkSection.UnitToggled "docket" "dk-9"))
                    |> viewing
                    |> Query.findAll [ dataPart "details" ]
                    |> Query.count (Expect.equal 1)
        , test "toggling a unit issues no request" <|
            \_ ->
                Main.requestsFor onWork (Page.WorkSectionMsg (WorkSection.UnitToggled "docket" "dk-9"))
                    |> Expect.equal []
        , test "a unit opened stays open when a later board is polled in" <|
            \_ ->
                let
                    first : Snapshot.Unit
                    first =
                        { unit | unit = "dk-1", step = "reading" }

                    second : Snapshot.Unit
                    second =
                        { unit | unit = "dk-2", step = "writing" }
                in
                update (TestPage.boardLoaded { emptyBoard | seq = 1, units = [ first, second ] }) onWork
                    |> update (Page.WorkSectionMsg (WorkSection.UnitToggled "docket" "dk-2"))
                    |> update (TestPage.boardLoaded { emptyBoard | seq = 2, units = [ { first | step = "styling the view" }, second ] })
                    |> viewing
                    |> Expect.all
                        [ Query.findAll [ dataPart "details" ] >> Query.count (Expect.equal 1)
                        , Query.find [ dataPart "details" ] >> Query.has [ dataPart "step", exactText "writing" ]
                        , Query.hasNot [ text "styling the view" ]
                        ]
        , test "the open units survive encodeModel and modelDecoder" <|
            \_ ->
                update (TestPage.boardLoaded { emptyBoard | units = [ unit ] }) onWork
                    |> update (Page.WorkSectionMsg (WorkSection.UnitToggled "docket" "dk-9"))
                    |> Page.encodeModel
                    |> Decode.decodeValue Page.modelDecoder
                    |> Result.map (viewing >> Query.findAll [ dataPart "details" ] >> Query.count (Expect.equal 1))
                    |> Result.withDefault (Expect.fail "the model did not decode")
        , test "a saved model without openUnits decodes with every unit closed" <|
            \_ ->
                update (TestPage.boardLoaded { emptyBoard | units = [ unit ] }) onWork
                    |> Page.encodeModel
                    |> Decode.decodeValue (Decode.dict Decode.value)
                    |> Result.map (Dict.remove "openUnits" >> Encode.dict identity identity)
                    |> Result.andThen (Decode.decodeValue Page.modelDecoder)
                    |> Result.map (viewing >> Query.findAll [ dataPart "details" ] >> Query.count (Expect.equal 0))
                    |> Result.withDefault (Expect.fail "the model did not decode")
        , test "each session's line on the Work tab has an id of its project and the session's current id" <|
            \_ ->
                let
                    running : Snapshot.Running
                    running =
                        Fixtures.running "S1"

                    board : Snapshot.Snapshot
                    board =
                        { emptyBoard | running = [ { running | formerly = [ "S0" ] } ], units = [ unitOf "al-1" "alpha" "S0" "", unitOf "be-1" "beta" "S1" "" ] }
                in
                onWork
                    |> update (TestPage.boardLoaded board)
                    |> viewing
                    |> Expect.all
                        [ Query.findAll [ id "work-line/alpha/S1", dataPiece "work-session", containing [ exactText "al-1" ] ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ id "work-line/beta/S1", dataPiece "work-session", containing [ exactText "be-1" ] ] >> Query.count (Expect.equal 1)
                        ]
        , test "a press on a bead's session jumps to that session's line under its project" <|
            \_ ->
                TestPage.stackToScroll (Page.WorkSessionPressed "alpha" "S1")
                    |> Expect.equal (Just ( "work-line/alpha/S1", Scroll.Jump ))
        , test "clicking a project's header sends ProjectToggled with its name" <|
            \_ ->
                closedWorkOf unit
                    |> Query.find [ dataPiece "work-project" ]
                    |> Query.find [ dataPart "header" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.WorkSectionMsg (WorkSection.ProjectToggled "docket"))
        , test "a project is unfolded until toggled, folded by one toggle and unfolded by a second" <|
            \_ ->
                let
                    toggled : Page.Msg
                    toggled =
                        Page.WorkSectionMsg (WorkSection.ProjectToggled "docket")

                    unfolded : Page.Model -> Expect.Expectation
                    unfolded m =
                        viewing m |> Query.findAll [ dataPiece "work-session" ] |> Query.count (Expect.equal 1)

                    folded : Page.Model -> Expect.Expectation
                    folded m =
                        viewing m |> Query.findAll [ dataPiece "work-session" ] |> Query.count (Expect.equal 0)

                    withUnit : Page.Model
                    withUnit =
                        update (TestPage.boardLoaded { emptyBoard | units = [ unit ] }) onWork
                in
                Expect.all
                    [ unfolded
                    , \m -> update toggled m |> folded
                    , \m -> update toggled m |> update toggled |> unfolded
                    ]
                    withUnit
        , test "toggling a project issues no request" <|
            \_ ->
                Main.requestsFor onWork (Page.WorkSectionMsg (WorkSection.ProjectToggled "docket"))
                    |> Expect.equal []
        , test "a folded project stays folded with its summary following a polled board, and another project stays unfolded" <|
            \_ ->
                let
                    board : Int -> String -> Snapshot.Snapshot
                    board seq standing =
                        { emptyBoard | seq = seq, units = [ { unit | standing = standing }, { unit | unit = "dk-1", project = "blog" } ] }
                in
                update (TestPage.boardLoaded (board 1 "working")) onWork
                    |> update (Page.WorkSectionMsg (WorkSection.ProjectToggled "docket"))
                    |> update (TestPage.boardLoaded (board 2 "done"))
                    |> viewing
                    |> Query.findAll [ dataPiece "work-project" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.has [ dataState "unfolded" ]
                        , Query.index 1 >> Query.has [ dataState "folded" ]
                        , Query.index 1 >> Query.find [ dataPart "summary" ] >> Query.has [ exactText "✓1" ]
                        , Query.index 1 >> Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.equal 0)
                        ]
        , test "a folded project's header sums the asks waiting of all its sessions" <|
            \_ ->
                update
                    (TestPage.boardLoaded
                        { emptyBoard
                            | units = [ unitOf "dk-1" "docket" "s1" "One", unitOf "dk-2" "docket" "s2" "Two" ]
                            , sessions =
                                [ sessionIn "s1" "docket" [ card, { card | id = "c2", status = Later } ]
                                , sessionIn "s2" "docket" [ { card | id = "c3" } ]
                                ]
                        }
                    )
                    onWork
                    |> update (Page.WorkSectionMsg (WorkSection.ProjectToggled "docket"))
                    |> viewing
                    |> Query.find [ dataPiece "work-project" ]
                    |> Query.find [ dataPart "waiting" ]
                    |> Query.has [ exactText "3 threads waiting" ]
        , test "units opened before a fold show their details again after the project is unfolded" <|
            \_ ->
                update (TestPage.boardLoaded { emptyBoard | units = [ { unit | unit = "dk-1" }, { unit | unit = "dk-2", branch = "worktree-dk-2" } ] }) onWork
                    |> update (Page.WorkSectionMsg (WorkSection.UnitToggled "docket" "dk-2"))
                    |> update (Page.WorkSectionMsg (WorkSection.ProjectToggled "docket"))
                    |> update (Page.WorkSectionMsg (WorkSection.ProjectToggled "docket"))
                    |> viewing
                    |> Query.findAll [ dataPiece "unit" ]
                    |> Expect.all
                        [ Query.index 1 >> Expect.all [ Query.find [ dataPart "id" ] >> Query.has [ exactText "dk-2" ], Query.find [ dataPart "details" ] >> Query.find [ dataPart "branch" ] >> Query.has [ exactText "worktree-dk-2" ] ]
                        , Query.index 0 >> Query.hasNot [ dataPart "details" ]
                        ]
        , test "the folded projects survive encodeModel and modelDecoder" <|
            \_ ->
                update (TestPage.boardLoaded { emptyBoard | units = [ unit ] }) onWork
                    |> update (Page.WorkSectionMsg (WorkSection.ProjectToggled "docket"))
                    |> Page.encodeModel
                    |> Decode.decodeValue Page.modelDecoder
                    |> Result.map (viewing >> Query.find [ dataPiece "work-project" ] >> Query.has [ dataState "folded" ])
                    |> Result.withDefault (Expect.fail "the model did not decode")
        , test "the saved page lists the folded projects only when something is folded" <|
            \_ ->
                let
                    foldedKey : Page.Model -> Result Decode.Error (Maybe (List String))
                    foldedKey m =
                        Page.encodeModel m |> Decode.decodeValue (Decode.maybe (Decode.field "foldedProjects" (Decode.list Decode.string)))
                in
                Expect.all
                    [ \m -> foldedKey m |> Expect.equal (Ok Nothing)
                    , \m -> update (Page.WorkSectionMsg (WorkSection.ProjectToggled "docket")) m |> foldedKey |> Expect.equal (Ok (Just [ "docket" ]))
                    , \m -> update (Page.WorkSectionMsg (WorkSection.ProjectToggled "docket")) m |> update (Page.WorkSectionMsg (WorkSection.ProjectToggled "docket")) |> foldedKey |> Expect.equal (Ok Nothing)
                    ]
                    onWork
        , test "a saved model without foldedProjects decodes with every project unfolded" <|
            \_ ->
                update (TestPage.boardLoaded { emptyBoard | units = [ unit ] }) onWork
                    |> update (Page.WorkSectionMsg (WorkSection.ProjectToggled "docket"))
                    |> Page.encodeModel
                    |> Decode.decodeValue (Decode.dict Decode.value)
                    |> Result.map (Dict.remove "foldedProjects" >> Encode.dict identity identity)
                    |> Result.andThen (Decode.decodeValue Page.modelDecoder)
                    |> Result.map (viewing >> Query.find [ dataPiece "work-project" ] >> Query.has [ dataState "unfolded" ])
                    |> Result.withDefault (Expect.fail "the model did not decode")
        , test "a unit shows in the Work section with its id, project, standing, title and step" <|
            \_ ->
                workOf unit
                    |> Expect.all
                        [ Query.find [ tag "h2" ] >> Query.has [ exactText "Work" ]
                        , Query.has [ text "dk-9" ]
                        , Query.has [ text "docket" ]
                        , Query.has [ text "Style guide" ]
                        , Query.has [ text "working" ]
                        , Query.has [ text "review round 2" ]
                        ]
        , test "a unit blocked on the owner shows as blocked on you with its why" <|
            \_ ->
                workOf { unit | standing = "blocked", waitingOn = "human", why = "2 questions" }
                    |> Expect.all
                        [ Query.has [ text "blocked on you" ]
                        , Query.has [ text "2 questions" ]
                        ]
        , test "a unit blocked on a time shows as blocked until that time with its why" <|
            \_ ->
                workOf { unit | standing = "blocked", waitingOn = "2026-12-18T14:30:00+01:00", until = "14:30", why = "usage pause" }
                    |> Expect.all
                        [ Query.has [ text "blocked until 14:30" ]
                        , Query.has [ text "usage pause" ]
                        ]
        , test "a stopped unit shows stopped with the standing it was" <|
            \_ ->
                workOf { unit | stopped = True }
                    |> Query.find [ dataPiece "unit" ]
                    |> Expect.all
                        [ Query.find [ dataPart "standing" ] >> Query.has [ exactText "stopped" ]
                        , Query.find [ dataPart "was" ] >> Query.has [ exactText "working" ]
                        ]
        , test "a stopped unit blocked on the owner is stopped and was blocked on you" <|
            \_ ->
                workOf { unit | standing = "blocked", waitingOn = "human", stopped = True }
                    |> Query.find [ dataPiece "unit" ]
                    |> Expect.all
                        [ Query.has [ dataState "stopped" ]
                        , Query.find [ dataPart "was" ] >> Query.has [ exactText "blocked on you" ]
                        ]
        , test "a stopped unit blocked on a time was blocked until that time" <|
            \_ ->
                workOf { unit | standing = "blocked", waitingOn = "2026-12-18T14:30:00+01:00", until = "14:30", stopped = True }
                    |> Query.find [ dataPiece "unit" ]
                    |> Expect.all
                        [ Query.find [ dataPart "standing" ] >> Query.has [ exactText "stopped" ]
                        , Query.find [ dataPart "was" ] >> Query.has [ exactText "blocked until 14:30" ]
                        ]
        , test "a stopped plain blocked unit was blocked" <|
            \_ ->
                workOf { unit | standing = "blocked", stopped = True }
                    |> Query.find [ dataPart "was" ]
                    |> Query.has [ exactText "blocked" ]
        , test "a done unit shows ready to land with its branch and land question" <|
            \_ ->
                workOf { unit | standing = "done", branch = "dk-3-thing", land = "Land dk-3 on main?", leftovers = [] }
                    |> Query.find [ dataPiece "unit" ]
                    |> Expect.all
                        [ Query.has [ text "ready to land" ]
                        , Query.has [ text "dk-3-thing" ]
                        , Query.has [ text "Land dk-3 on main?" ]
                        ]
        , test "a landed unit shows its leftovers" <|
            \_ ->
                workOf { unit | standing = "landed", leftovers = [ "dk-4-x not on main" ] }
                    |> Query.find [ dataPiece "unit" ]
                    |> Expect.all
                        [ Query.has [ text "landed" ]
                        , Query.has [ text "dk-4-x not on main" ]
                        ]
        , test "a unit that is not stopped does not show stopped" <|
            \_ ->
                workOf unit
                    |> Query.hasNot [ text "stopped" ]
        ]


dispatching : Snapshot.Running
dispatching =
    let
        running : Snapshot.Running
        running =
            Fixtures.running "s1"
    in
    { running | name = "Docket dispatch", status = "busy" }


fixing : Snapshot.Running
fixing =
    let
        running : Snapshot.Running
        running =
            Fixtures.running "s3"
    in
    { running | name = "Fix fonts", project = "shop", docket = "off" }


tidying : Snapshot.Running
tidying =
    let
        running : Snapshot.Running
        running =
            Fixtures.running "s4"
    in
    { running | name = "Tidy shelves", project = "shop" }


closedWorkOf : Snapshot.Unit -> Query.Single Page.Msg
closedWorkOf u =
    update (TestPage.boardLoaded { emptyBoard | units = [ u ] }) onWork
        |> viewing
        |> Query.find [ id "work" ]


{-| The Work section with the unit's line clicked open.
-}
workOf : Snapshot.Unit -> Query.Single Page.Msg
workOf u =
    update (TestPage.boardLoaded { emptyBoard | units = [ u ] }) onWork
        |> update (Page.WorkSectionMsg (WorkSection.UnitToggled u.project u.unit))
        |> viewing
        |> Query.find [ id "work" ]


workBeadLink : Query.Single Page.Msg
workBeadLink =
    update (TestPage.boardLoaded { emptyBoard | prefixes = [ "dk" ], units = [ unit ] }) onWork
        |> viewing
        |> Query.find [ id "work" ]
        |> Query.find [ dataPiece "unit" ]
        |> Query.find [ dataPart "bead-link" ]
