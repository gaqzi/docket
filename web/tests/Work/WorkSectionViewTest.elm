module Work.WorkSectionViewTest exposing (suite)

import Connection.Connection as Connection
import Expect
import Fixtures exposing (emptyUnit)
import Html
import Html.Attributes
import Json.Encode as Encode
import Kit.RichView as RichView
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, exactText, id, tag, text)
import TestQuery exposing (dataPart, dataPiece, dataState)
import Time
import Work.WorkSection as WorkSection


type Msg
    = Toggled
    | Opened String
    | Hovered String RichView.Anchor
    | Left


suite : Test
suite =
    describe "the work pieces"
        [ workSuite
        , projectSuite
        , foldSuite
        , summarySuite
        , sessionSuite
        , inTerminalSuite
        , lineSuite
        , progressSuite
        , startedSuite
        , idSuite
        , iconSuite
        , detailsSuite
        ]


workSuite : Test
workSuite =
    describe "Piece.work"
        [ test "the work section is a section with id work, data-piece work and data-state default" <|
            \_ ->
                WorkSection.work { runs = Html.text "", projects = [] }
                    |> Query.fromHtml
                    |> Query.has
                        [ tag "section"
                        , attribute (Html.Attributes.id "work")
                        , dataPiece "work"
                        , dataState "default"
                        ]
        , test "the Work heading comes first, then the projects in the given order" <|
            \_ ->
                WorkSection.work { runs = Html.text "", projects = [ ( "docket", project "docket" ), ( "shop", project "shop" ) ] }
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.children [] >> Query.index 0 >> Query.has [ tag "h2", exactText "Work" ]
                        , Query.findAll [ dataPiece "work-project" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "work-project" ] >> Query.index 0 >> Query.find [ dataPart "name" ] >> Query.has [ exactText "docket" ]
                        , Query.findAll [ dataPiece "work-project" ] >> Query.index 1 >> Query.find [ dataPart "name" ] >> Query.has [ exactText "shop" ]
                        ]
        ]


projectSuite : Test
projectSuite =
    describe "Piece.workProject"
        [ test "a project shows its name and holds its sessions in the given order" <|
            \_ ->
                projectWith "docket" [] False 0 [ ( "s1", session "Docket dispatch" 0 [] ), ( "s2", session "s-9f8e7d" 0 [] ) ]
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.has [ dataPiece "work-project" ]
                        , Query.find [ dataPart "name" ] >> Query.has [ exactText "docket" ]
                        , Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "work-session" ] >> Query.index 0 >> Query.find [ dataPart "label" ] >> Query.has [ exactText "Docket dispatch" ]
                        , Query.findAll [ dataPiece "work-session" ] >> Query.index 1 >> Query.find [ dataPart "label" ] >> Query.has [ exactText "s-9f8e7d" ]
                        ]
        ]


summarySuite : Test
summarySuite =
    describe "Piece.workSummary"
        [ test "no units give no states" <|
            \_ -> WorkSection.workSummary [] |> Expect.equal []
        , test "states are counted and listed in the fixed order whatever the units' order" <|
            \_ ->
                WorkSection.workSummary
                    [ unitIn "working" ""
                    , unitIn "landed" ""
                    , unitIn "blocked" ""
                    , unitIn "bogus" ""
                    , unitIn "working" ""
                    , unitIn "done" ""
                    , unitIn "blocked" "human"
                    , { base | stopped = True }
                    , { base | standing = "blocked", until = "14:30" }
                    ]
                    |> Expect.equal
                        [ ( "ready to land", 1 )
                        , ( "blocked on you", 1 )
                        , ( "blocked until", 1 )
                        , ( "blocked", 1 )
                        , ( "working", 2 )
                        , ( "stopped", 1 )
                        , ( "landed", 1 )
                        , ( "other", 1 )
                        ]
        , test "only the states present are listed" <|
            \_ ->
                WorkSection.workSummary [ unitIn "landed" "", unitIn "done" "", unitIn "landed" "" ]
                    |> Expect.equal [ ( "ready to land", 1 ), ( "landed", 2 ) ]
        ]


foldSuite : Test
foldSuite =
    describe "Piece.workProject fold"
        [ test "an unfolded project has data-state unfolded and a header with aria-expanded true" <|
            \_ ->
                projectWith "docket" [] False 0 []
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.has [ dataPiece "work-project", dataState "unfolded" ]
                        , Query.find [ dataPart "header" ] >> Query.has [ tag "button", attribute (Html.Attributes.attribute "aria-expanded" "true") ]
                        ]
        , test "a folded project has data-state folded and aria-expanded false" <|
            \_ ->
                projectWith "docket" [] True 0 []
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.has [ dataPiece "work-project", dataState "folded" ]
                        , Query.find [ dataPart "header" ] >> Query.has [ attribute (Html.Attributes.attribute "aria-expanded" "false") ]
                        ]
        , test "clicking the header sends onToggle" <|
            \_ ->
                projectWith "docket" [] False 0 []
                    |> header
                    |> Event.simulate Event.click
                    |> Event.expect Toggled
        , test "the header holds the name in a span" <|
            \_ ->
                projectWith "docket" [] False 0 []
                    |> header
                    |> Query.find [ dataPart "name" ]
                    |> Query.has [ tag "span", exactText "docket" ]
        , test "the header reads chevron, name, summary in order, unfolded" <|
            \_ ->
                projectWith "docket" [ unitIn "working" "" ] False 0 []
                    |> header
                    |> Expect.all
                        [ Query.children [] >> Query.count (Expect.equal 3)
                        , Query.children [] >> Query.index 0 >> Query.has [ exactText "▾" ]
                        , Query.children [] >> Query.index 1 >> Query.has [ dataPart "name" ]
                        , Query.children [] >> Query.index 2 >> Query.has [ dataPart "summary" ]
                        ]
        , test "the folded header reads a right chevron, name, summary, then waiting" <|
            \_ ->
                projectWith "docket" [ unitIn "working" "" ] True 2 []
                    |> header
                    |> Expect.all
                        [ Query.children [] >> Query.count (Expect.equal 4)
                        , Query.children [] >> Query.index 0 >> Query.has [ exactText "▸" ]
                        , Query.children [] >> Query.index 1 >> Query.has [ dataPart "name" ]
                        , Query.children [] >> Query.index 2 >> Query.has [ dataPart "summary" ]
                        , Query.children [] >> Query.index 3 >> Query.has [ dataPart "waiting", exactText "2 threads waiting" ]
                        ]
        , test "a folded project with one thread waiting says 1 thread waiting" <|
            \_ ->
                projectWith "docket" [] True 1 []
                    |> header
                    |> Query.find [ dataPart "waiting" ]
                    |> Query.has [ exactText "1 thread waiting" ]
        , test "a folded project with nothing waiting shows no waiting part" <|
            \_ ->
                projectWith "docket" [] True 0 []
                    |> header
                    |> Query.hasNot [ dataPart "waiting" ]
        , test "an unfolded project shows no waiting part even with threads waiting" <|
            \_ ->
                projectWith "docket" [] False 3 []
                    |> header
                    |> Query.hasNot [ dataPart "waiting" ]
        , test "the summary is an image whose label and title name each state with its count" <|
            \_ ->
                projectWith "docket" [ unitIn "done" "", unitIn "blocked" "human", unitIn "working" "", unitIn "working" "" ] False 0 []
                    |> header
                    |> Query.find [ dataPart "summary" ]
                    |> Query.has
                        [ attribute (Html.Attributes.attribute "role" "img")
                        , attribute (Html.Attributes.attribute "aria-label" "1 ready to land, 1 blocked on you, 2 working")
                        , attribute (Html.Attributes.title "1 ready to land, 1 blocked on you, 2 working")
                        , exactText "✓1 !1 ▶2"
                        ]
        , test "a project with no units has no summary in its header" <|
            \_ ->
                projectWith "docket" [] False 0 []
                    |> header
                    |> Query.findAll [ attribute (Html.Attributes.attribute "role" "img") ]
                    |> Query.count (Expect.equal 0)
        , test "folded sessions are not rendered" <|
            \_ ->
                projectWith "docket" [] True 0 [ ( "s1", session "Docket dispatch" 0 [] ) ]
                    |> Query.fromHtml
                    |> Query.findAll [ dataPiece "work-session" ]
                    |> Query.count (Expect.equal 0)
        , describe "data-blocked"
            [ test "a unit blocked on you marks the header and not the piece" <|
                \_ ->
                    projectWith "docket" [ unitIn "working" "", unitIn "blocked" "human" ] True 0 []
                        |> header
                        |> Query.has [ attribute (Html.Attributes.attribute "data-blocked" "true") ]
            , unmarked "a blocked unit waiting on nothing leaves it unmarked" [ unitIn "blocked" "" ]
            , unmarked "a unit blocked until a time leaves it unmarked" [ { base | standing = "blocked", until = "14:30" } ]
            , unmarked "a working unit leaves it unmarked" [ unitIn "working" "" ]
            , unmarked "a done unit leaves it unmarked" [ unitIn "done" "" ]
            , unmarked "a stopped blocked-on-you unit leaves it unmarked" [ { base | standing = "blocked", waitingOn = "human", stopped = True } ]
            , unmarked "a project with no units leaves it unmarked" []
            ]
        ]


unmarked : String -> List Snapshot.Unit -> Test
unmarked name units =
    test name <|
        \_ ->
            projectWith "docket" units False 0 []
                |> header
                |> Query.has [ attribute (Html.Attributes.attribute "data-blocked" "false") ]


inTerminalSuite : Test
inTerminalSuite =
    describe "a project with a session waiting in its terminal or idle is marked blocked, its header's words counting units only"
        (List.map
            (\row_ ->
                test row_.name <|
                    \_ ->
                        WorkSection.workProject { name = "docket", units = [ unitIn "working" "" ], folded = row_.folded, waiting = 0, inTerminal = row_.inTerminal, idle = row_.idle, onToggle = Toggled, sessions = [] }
                            |> header
                            |> Expect.all
                                [ Query.has [ attribute (Html.Attributes.attribute "data-blocked" "true") ]
                                , Query.children [] >> Query.count (Expect.equal 3)
                                , Query.find [ dataPart "summary" ] >> Query.has [ attribute (Html.Attributes.attribute "aria-label" "1 working") ]
                                ]
            )
            [ { name = "waiting in its terminal, unfolded", folded = False, inTerminal = True, idle = False }
            , { name = "waiting in its terminal, folded", folded = True, inTerminal = True, idle = False }
            , { name = "idle, unfolded", folded = False, inTerminal = False, idle = True }
            , { name = "idle, folded", folded = True, inTerminal = False, idle = True }
            ]
        )


sessionSuite : Test
sessionSuite =
    describe "Piece.workSession"
        [ test "a session shows its label and holds its units in the given order" <|
            \_ ->
                session "Docket dispatch" 0 [ closed (unit "dk-2"), closed (unit "dk-1") ]
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.has [ dataPiece "work-session" ]
                        , Query.find [ dataPart "label" ] >> Query.has [ exactText "Docket dispatch" ]
                        , Query.findAll [ dataPiece "unit" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "unit" ] >> Query.index 0 >> Query.find [ dataPart "id" ] >> Query.has [ exactText "dk-2" ]
                        , Query.findAll [ dataPiece "unit" ] >> Query.index 1 >> Query.find [ dataPart "id" ] >> Query.has [ exactText "dk-1" ]
                        ]
        , test "a session with no waiting asks says nothing about waiting" <|
            \_ ->
                session "Docket dispatch" 0 []
                    |> Query.fromHtml
                    |> Query.hasNot [ dataPart "waiting" ]
        , test "a session with one waiting thread says 1 thread waiting" <|
            \_ ->
                session "Docket dispatch" 1 []
                    |> Query.fromHtml
                    |> Query.find [ dataPart "waiting" ]
                    |> Query.has [ exactText "1 thread waiting" ]
        , test "a session with two waiting threads says 2 threads waiting" <|
            \_ ->
                session "Docket dispatch" 2 []
                    |> Query.fromHtml
                    |> Query.find [ dataPart "waiting" ]
                    |> Query.has [ exactText "2 threads waiting" ]
        , test "a session with a status and without docket says both" <|
            \_ ->
                WorkSection.workSession { label = "Fix fonts", status = "waiting: permission prompt", marked = False, about = [], withoutDocket = True, waiting = 0, units = [], onMessage = Nothing, messages = [], box = Nothing, note = Nothing }
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.find [ dataPart "status" ] >> Query.has [ exactText "waiting: permission prompt" ]
                        , Query.find [ dataPart "no-docket" ] >> Query.has [ exactText "without docket" ]
                        ]
        , test "a landing note stands on the line after the status and \"without docket\", before the threads waiting and Message" <|
            \_ ->
                WorkSection.workSession { label = "Fix fonts", status = "busy", marked = False, about = [], withoutDocket = True, waiting = 2, units = [], onMessage = Just Toggled, messages = [], box = Nothing, note = Just "landing" }
                    |> Query.fromHtml
                    |> Query.find [ class "session-line" ]
                    |> Query.children []
                    |> Expect.all
                        [ Query.count (Expect.equal 6)
                        , Query.index 0 >> Query.has [ exactText "Fix fonts" ]
                        , Query.index 1 >> Query.has [ exactText "busy" ]
                        , Query.index 2 >> Query.has [ exactText "without docket" ]
                        , Query.index 3 >> Query.has [ dataPart "landing", exactText "landing" ]
                        , Query.index 4 >> Query.has [ exactText "2 threads waiting" ]
                        , Query.index 5 >> Query.has [ dataPart "message-button" ]
                        ]
        , test "a session with no status and not without docket says neither" <|
            \_ ->
                session "Docket dispatch" 0 []
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.hasNot [ dataPart "status" ]
                        , Query.hasNot [ dataPart "no-docket" ]
                        ]
        , test "a session that takes messages has the Message button last on its line, named for it" <|
            \_ ->
                messaging (Just Toggled)
                    |> Query.find [ class "session-line" ]
                    |> Query.children []
                    |> Query.index -1
                    |> Query.has
                        [ tag "button"
                        , dataPart "message-button"
                        , exactText "Message"
                        , attribute (Html.Attributes.attribute "aria-label" "Message Fix fonts")
                        ]
        , test "clicking the Message button sends onMessage" <|
            \_ ->
                messaging (Just Toggled)
                    |> Query.find [ dataPart "message-button" ]
                    |> Event.simulate Event.click
                    |> Event.expect Toggled
        , test "a session that takes no message has no Message button" <|
            \_ ->
                messaging Nothing
                    |> Query.hasNot [ dataPart "message-button" ]
        , test "the line comes first, then what is about the session, the messages, the box and the units" <|
            \_ ->
                messaging Nothing
                    |> Query.children []
                    |> Expect.all
                        [ Query.count (Expect.equal 5)
                        , Query.index 0 >> Query.has [ class "session-line" ]
                        , Query.index 1 >> Query.has [ dataPart "about", exactText "about it" ]
                        , Query.index 2 >> Query.has [ exactText "a message" ]
                        , Query.index 3 >> Query.has [ exactText "the box" ]
                        , Query.index 4 >> Query.has [ exactText "a unit" ]
                        ]
        , test "with nothing about the session its place stays, empty, so that what follows does not move" <|
            \_ ->
                session "Docket dispatch" 0 []
                    |> Query.fromHtml
                    |> Query.children []
                    |> Query.index 1
                    |> Expect.all
                        [ Query.has [ tag "div", dataPart "about" ]
                        , Query.children [] >> Query.count (Expect.equal 0)
                        ]
        , describe "the status carries data-marked only when the session is marked"
            [ test "marked" <|
                \_ ->
                    withStatus True
                        |> Query.find [ dataPart "status" ]
                        |> Query.has [ attribute (Html.Attributes.attribute "data-marked" "true") ]
            , test "not marked" <|
                \_ ->
                    withStatus False
                        |> Query.find [ dataPart "status" ]
                        |> Expect.all
                            [ Query.hasNot [ attribute (Html.Attributes.attribute "data-marked" "true") ]
                            , Query.hasNot [ attribute (Html.Attributes.attribute "data-marked" "false") ]
                            ]
            ]
        , test "an identified session with a message and an open box has the id on its outermost element, above the line" <|
            \_ ->
                WorkSection.identifiedWorkSession "work-line/alpha/S1"
                    { label = "Fix fonts"
                    , status = ""
                    , marked = False
                    , about = []
                    , withoutDocket = False
                    , waiting = 0
                    , units = []
                    , onMessage = Nothing
                    , messages = [ Html.div [] [ Html.text "a message" ] ]
                    , box = Just (Html.div [] [ Html.text "the box" ])
                    , note = Nothing
                    }
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.has [ id "work-line/alpha/S1", dataPiece "work-session" ]
                        , Query.children []
                            >> Query.first
                            >> Query.has [ class "session-line", exactText "Fix fonts" ]
                        ]
        ]


messaging : Maybe Msg -> Query.Single Msg
messaging onMessage =
    WorkSection.workSession
        { label = "Fix fonts"
        , status = ""
        , marked = False
        , about = [ ( "about", Html.div [] [ Html.text "about it" ] ) ]
        , withoutDocket = False
        , waiting = 2
        , units = [ Html.div [] [ Html.text "a unit" ] ]
        , onMessage = onMessage
        , messages = [ Html.div [] [ Html.text "a message" ] ]
        , box = Just (Html.div [] [ Html.text "the box" ])
        , note = Nothing
        }
        |> Query.fromHtml


withStatus : Bool -> Query.Single Msg
withStatus marked =
    WorkSection.workSession { label = "Fix fonts", status = "idle since 10:42", marked = marked, about = [], withoutDocket = False, waiting = 0, units = [], onMessage = Nothing, messages = [], box = Nothing, note = Nothing }
        |> Query.fromHtml


lineSuite : Test
lineSuite =
    describe "a unit's line"
        [ test "a closed unit is a row holding the icon, the id and a toggle button with the title, and no details" <|
            \_ ->
                WorkSection.unit (unitConfig False) { base | unit = "dk-2", title = "Report drop area", branch = "worktree-dk-2" }
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.has [ dataPiece "unit" ]
                        , Query.find [ class "unit-line" ] >> Query.has [ tag "div" ]
                        , Query.find [ class "unit-line" ] >> Query.find [ dataPart "icon" ] >> Query.has [ exactText "▶" ]
                        , Query.find [ class "unit-line" ] >> Query.find [ dataPart "id" ] >> Query.has [ exactText "dk-2" ]
                        , Query.find [ dataPart "line" ] >> Query.has [ tag "button" ]
                        , Query.find [ dataPart "line" ] >> Query.find [ dataPart "title" ] >> Query.has [ exactText "Report drop area" ]
                        , Query.hasNot [ dataPart "details" ]
                        ]
        , test "the row reads icon, id, toggle button in order" <|
            \_ ->
                row base
                    |> Query.children []
                    |> Expect.all
                        [ Query.count (Expect.equal 3)
                        , Query.index 0 >> Query.has [ dataPart "icon" ]
                        , Query.index 1 >> Query.has [ dataPart "id" ]
                        , Query.index 2 >> Query.has [ tag "button", dataPart "line" ]
                        ]
        , test "the id and the icon are not inside the toggle button" <|
            \_ ->
                WorkSection.unit (unitConfig False) base
                    |> Query.fromHtml
                    |> Query.find [ dataPart "line" ]
                    |> Expect.all
                        [ Query.hasNot [ dataPart "icon" ]
                        , Query.hasNot [ dataPart "id" ]
                        , Query.hasNot [ tag "a" ]
                        ]
        , test "the line does not show the branch, nor the project" <|
            \_ ->
                WorkSection.unit (unitConfig False) { base | standing = "done", branch = "worktree-dk-2", land = "Land dk-2?", project = "/work/p" }
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.hasNot [ text "worktree-dk-2" ]
                        , Query.hasNot [ dataPart "project" ]
                        ]
        , test "a closed line says aria-expanded false" <|
            \_ ->
                WorkSection.unit (unitConfig False) base
                    |> Query.fromHtml
                    |> Query.find [ dataPart "line" ]
                    |> Query.has [ attribute (Html.Attributes.attribute "aria-expanded" "false") ]
        , test "an open line says aria-expanded true" <|
            \_ ->
                WorkSection.unit (unitConfig True) base
                    |> Query.fromHtml
                    |> Query.find [ dataPart "line" ]
                    |> Query.has [ attribute (Html.Attributes.attribute "aria-expanded" "true") ]
        , test "a click on the row sends the toggle message, whichever the unit's state" <|
            \_ ->
                [ False, True ]
                    |> List.map
                        (\open ->
                            WorkSection.unit (unitConfig open) base
                                |> Query.fromHtml
                                |> Query.find [ class "unit-line" ]
                                |> Event.simulate Event.click
                                |> Event.toResult
                        )
                    |> Expect.equal [ Ok Toggled, Ok Toggled ]
        , test "the toggle button has no click handler of its own, its click bubbles to the row" <|
            \_ ->
                WorkSection.unit (unitConfig False) base
                    |> Query.fromHtml
                    |> Query.find [ dataPart "line" ]
                    |> Event.simulate Event.click
                    |> Event.toResult
                    |> Expect.err
        ]


idSuite : Test
idSuite =
    describe "a unit's id"
        [ test "an id of a known prefix is a bead link" <|
            \_ ->
                row { base | unit = "dk-1" }
                    |> Query.find [ dataPart "id" ]
                    |> Query.find [ tag "a", dataPart "bead-link" ]
                    |> Query.has [ exactText "dk-1" ]
        , test "an id of no known prefix is plain text with no link" <|
            \_ ->
                row { base | unit = "worker-review" }
                    |> Query.find [ dataPart "id" ]
                    |> Expect.all
                        [ Query.has [ exactText "worker-review" ]
                        , Query.hasNot [ tag "a" ]
                        , Query.hasNot [ dataPart "bead-link" ]
                        ]
        , test "with no prefixes known no id is a link" <|
            \_ ->
                WorkSection.unit { open = False, onToggle = Toggled, prefixes = [], onBead = Opened, onBeadHover = Hovered, onBeadLeave = Left, connection = repliedAt 0 (Just (on26 10 10)) } base
                    |> Query.fromHtml
                    |> Query.hasNot [ dataPart "bead-link" ]
        , test "clicking the id link sends onBead with the id, and not the toggle" <|
            \_ ->
                row { base | unit = "dk-1" }
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Opened "dk-1")
        , test "pointing at the id link sends onBeadHover with the id and its anchor" <|
            \_ ->
                row { base | unit = "dk-1" }
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate (Event.custom "mouseenter" enterEvent)
                    |> Event.expect (Hovered "dk-1" { left = 10, bottom = 36 })
        , test "moving off the id link sends onBeadLeave" <|
            \_ ->
                row { base | unit = "dk-1" }
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate (Event.custom "mouseleave" (Encode.object []))
                    |> Event.expect Left
        , test "a bead id in the title stays plain text" <|
            \_ ->
                WorkSection.unit (unitConfig False) { base | title = "Fix dk-7 first" }
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.find [ dataPart "title" ] >> Query.hasNot [ tag "a" ]
                        , Query.findAll [ dataPart "bead-link" ] >> Query.count (Expect.equal 1)
                        ]
        , test "a bead id in the details stays plain text" <|
            \_ ->
                WorkSection.unit (unitConfig True) { base | step = "after dk-7", why = "see dk-8" }
                    |> Query.fromHtml
                    |> Query.find [ dataPart "details" ]
                    |> Query.hasNot [ dataPart "bead-link" ]
        ]


iconSuite : Test
iconSuite =
    describe "a unit's icon, state and accessible name"
        (List.map
            (\{ name, given, state, icon, label } ->
                test name <|
                    \_ ->
                        WorkSection.unit (unitConfig False) given
                            |> Query.fromHtml
                            |> Expect.all
                                [ Query.has [ dataPiece "unit", dataState state ]
                                , Query.find [ dataPart "icon" ]
                                    >> Expect.all
                                        [ Query.has [ exactText icon ]
                                        , Query.has [ attribute (Html.Attributes.attribute "role" "img") ]
                                        , Query.has [ attribute (Html.Attributes.attribute "aria-label" label) ]
                                        , Query.has [ attribute (Html.Attributes.title label) ]
                                        ]
                                ]
            )
            [ { name = "working is ▶", given = { base | standing = "working" }, state = "working", icon = "▶", label = "working" }
            , { name = "blocked on you is !", given = { base | standing = "blocked", waitingOn = "human" }, state = "blocked on you", icon = "!", label = "blocked on you" }
            , { name = "blocked until is ◷ and names the time", given = { base | standing = "blocked", until = "14:30" }, state = "blocked until", icon = "◷", label = "blocked until 14:30" }
            , { name = "blocked is ‖", given = { base | standing = "blocked" }, state = "blocked", icon = "‖", label = "blocked" }
            , { name = "done is ✓ and ready to land", given = { base | standing = "done" }, state = "ready to land", icon = "✓", label = "ready to land" }
            , { name = "landed is ○", given = { base | standing = "landed" }, state = "landed", icon = "○", label = "landed" }
            , { name = "a stopped unit is ■ whatever its standing", given = { base | standing = "working", stopped = True }, state = "stopped", icon = "■", label = "stopped" }
            , { name = "a stopped blocked-on-you unit is ■", given = { base | standing = "blocked", waitingOn = "human", stopped = True }, state = "stopped", icon = "■", label = "stopped" }
            , { name = "an unknown standing is ? named by its text", given = { base | standing = "paused" }, state = "other", icon = "?", label = "paused" }
            , { name = "an empty standing is ? named unknown", given = { base | standing = "" }, state = "other", icon = "?", label = "unknown" }
            ]
        )


detailsSuite : Test
detailsSuite =
    describe "a unit's details"
        [ test "an open unit holds its details after the line, standing, step and why in that order" <|
            \_ ->
                drawsDetails [ "standing", "step", "why" ] { base | standing = "working", step = "green", why = "to see standings" }
        , test "the details hold the unit's own text" <|
            \_ ->
                openDetails { base | standing = "blocked", until = "14:30", step = "green", why = "to see standings" }
                    |> Expect.all
                        [ Query.find [ dataPart "standing" ] >> Query.has [ exactText "blocked until 14:30" ]
                        , Query.find [ dataPart "step" ] >> Query.has [ exactText "green" ]
                        , Query.find [ dataPart "why" ] >> Query.has [ exactText "to see standings" ]
                        ]
        , test "a ready to land unit adds its branch and land question after the why" <|
            \_ ->
                drawsDetails [ "standing", "step", "why", "branch", "land" ] { base | standing = "done", branch = "feat/x", land = "Land feat/x?" }
        , test "the branch and land parts hold their text" <|
            \_ ->
                openDetails { base | standing = "done", branch = "feat/x", land = "Land feat/x?" }
                    |> Expect.all
                        [ Query.find [ dataPart "branch" ] >> Query.has [ exactText "feat/x" ]
                        , Query.find [ dataPart "land" ] >> Query.has [ exactText "Land feat/x?" ]
                        ]
        , test "an empty branch and an empty land draw no part" <|
            \_ ->
                openDetails { base | standing = "done", branch = "", land = "" }
                    |> Expect.all
                        [ Query.hasNot [ dataPart "branch" ]
                        , Query.hasNot [ dataPart "land" ]
                        ]
        , test "a stopped unit adds a was part right after the standing, holding its underlying standing" <|
            \_ ->
                drawsDetails [ "standing", "was", "step", "why" ] { base | standing = "working", stopped = True }
        , test "a stopped unit's was part holds its underlying standing text" <|
            \_ ->
                openDetails { base | standing = "working", stopped = True }
                    |> Query.find [ dataPart "was" ]
                    |> Query.has [ exactText "working" ]
        , test "a stopped unit's was part holds the standing's label, not its raw standing" <|
            \_ ->
                Expect.all
                    [ \_ -> openDetails { base | standing = "blocked", waitingOn = "human", stopped = True } |> Query.find [ dataPart "was" ] |> Query.has [ exactText "blocked on you" ]
                    , \_ -> openDetails { base | standing = "blocked", waitingOn = "2026-12-18T14:30:00+01:00", until = "14:30", stopped = True } |> Query.find [ dataPart "was" ] |> Query.has [ exactText "blocked until 14:30" ]
                    , \_ -> openDetails { base | standing = "blocked", stopped = True } |> Query.find [ dataPart "was" ] |> Query.has [ exactText "blocked" ]
                    ]
                    ()
        , test "a unit that is not stopped draws no was part" <|
            \_ ->
                openDetails base
                    |> Query.hasNot [ dataPart "was" ]
        , test "a landed unit adds one leftover part per leftover, in order, after the why" <|
            \_ ->
                drawsDetails [ "standing", "step", "why", "leftover", "leftover" ] { base | standing = "landed", leftovers = [ "worktree kept", "branch kept" ] }
        , test "the leftover parts hold the leftovers' text" <|
            \_ ->
                openDetails { base | standing = "landed", leftovers = [ "worktree kept", "branch kept" ] }
                    |> Expect.all
                        [ Query.findAll [ dataPart "leftover" ] >> Query.index 0 >> Query.has [ exactText "worktree kept" ]
                        , Query.findAll [ dataPart "leftover" ] >> Query.index 1 >> Query.has [ exactText "branch kept" ]
                        ]
        ]


{-| The details of an open unit.
-}
openDetails : Snapshot.Unit -> Query.Single Msg
openDetails given =
    WorkSection.unit (unitConfig True) given
        |> Query.fromHtml
        |> Query.find [ dataPart "details" ]


{-| The open unit's elements are the details' direct children, each carrying its
data-part, in this order.
-}
drawsDetails : List String -> Snapshot.Unit -> Expect.Expectation
drawsDetails names given =
    openDetails given
        |> Query.children []
        |> Expect.all
            (Query.count (Expect.equal (List.length names))
                :: List.indexedMap (\i name -> Query.index i >> Query.has [ dataPart name ]) names
            )


unitConfig : Bool -> { open : Bool, onToggle : Msg, prefixes : List String, onBead : String -> Msg, onBeadHover : String -> RichView.Anchor -> Msg, onBeadLeave : Msg, connection : Connection.State }
unitConfig open =
    { open = open, onToggle = Toggled, prefixes = [ "dk" ], onBead = Opened, onBeadHover = Hovered, onBeadLeave = Left, connection = repliedAt 0 (Just (on26 10 10)) }


{-| A page whose zone is that many minutes ahead of UTC, its last snapshot reply
timed at that time.
-}
repliedAt : Int -> Maybe Time.Posix -> Connection.State
repliedAt offset reply =
    Connection.initial
        |> Connection.clockRead offset
        |> (\state -> Maybe.withDefault state (Maybe.map (\time -> Connection.replyTimed time state) reply))


{-| A time of 2026-12-26 in UTC; hours past 23 or below 0 are of the days around it.
-}
on26 : Int -> Int -> Time.Posix
on26 hour minute =
    Time.millisToPosix (1798243200000 + (hour * 60 + minute) * 60000)


figures : Snapshot.Progress
figures =
    { stories = 4, storiesDone = 1, lastStep = "dk-9.2", started = on26 7 0, timedTo = on26 10 0, worked = 7200, waited = 1500, storyTimes = [] }


{-| A working unit whose record has the progress group.
-}
dispatch : Snapshot.Unit
dispatch =
    { base | progress = Just figures }


{-| A done dispatch of one story that worked and waited that many seconds.
-}
doneAfter : Int -> Int -> Snapshot.Unit
doneAfter worked waited =
    { dispatch | standing = "done", progress = Just { figures | stories = 1, storiesDone = 1, worked = worked, waited = waited } }


{-| A working unit with that progress and no step or wait to name.
-}
timed : { recordedAt : Time.Posix, done : Int, stories : Int, times : List Int, worked : Int } -> Snapshot.Unit
timed record =
    { base | progress = Just { figures | stories = record.stories, storiesDone = record.done, lastStep = "", timedTo = record.recordedAt, worked = record.worked, waited = 0, storyTimes = record.times } }


blockedOn : String -> Snapshot.Unit -> Snapshot.Unit
blockedOn waitingOn given =
    { given | standing = "blocked", waitingOn = waitingOn }


gone : Snapshot.Unit -> Snapshot.Unit
gone given =
    { given | stopped = True }


lastPart : List { name : String, given : Snapshot.Unit, offset : Int, reply : Maybe Time.Posix, want : String } -> List Test
lastPart =
    List.map
        (\row_ ->
            test row_.name <|
                \_ ->
                    let
                        config : { open : Bool, onToggle : Msg, prefixes : List String, onBead : String -> Msg, onBeadHover : String -> RichView.Anchor -> Msg, onBeadLeave : Msg, connection : Connection.State }
                        config =
                            unitConfig False
                    in
                    WorkSection.unit { config | connection = repliedAt row_.offset row_.reply } row_.given
                        |> Query.fromHtml
                        |> Query.find [ dataPart "progress" ]
                        |> Query.has [ exactText row_.want ]
        )


progressSuite : Test
progressSuite =
    describe "a unit's progress"
        [ describe "says the story it is at, how many are done, the time worked and the time waited on the owner"
            (List.map
                (\row_ ->
                    test row_.name <|
                        \_ ->
                            let
                                config : { open : Bool, onToggle : Msg, prefixes : List String, onBead : String -> Msg, onBeadHover : String -> RichView.Anchor -> Msg, onBeadLeave : Msg, connection : Connection.State }
                                config =
                                    unitConfig False
                            in
                            WorkSection.unit { config | connection = repliedAt 0 row_.reply } row_.given
                                |> Query.fromHtml
                                |> Query.find [ dataPart "progress" ]
                                |> Query.has [ exactText row_.want ]
                )
                [ { name = "working, the time since the record is worked", given = dispatch, reply = Just (on26 10 10), want = "dk-9.2 · 1 of 4 stories done · 2 h 10 min worked · 25 min waiting on you · no estimate until the next story is done" }
                , { name = "blocked on the owner, it is waited", given = { dispatch | standing = "blocked", waitingOn = "human" }, reply = Just (on26 10 10), want = "dk-9.2 · 1 of 4 stories done · 2 h worked · 35 min waiting on you · no estimate until the next story is done" }
                , { name = "blocked on the owner with its session gone, it is still waited", given = { dispatch | standing = "blocked", waitingOn = "human", stopped = True }, reply = Just (on26 10 10), want = "dk-9.2 · 1 of 4 stories done · 2 h worked · 35 min waiting on you · no estimate until the next story is done" }
                , { name = "blocked until a time, it is neither", given = { dispatch | standing = "blocked", waitingOn = "2026-12-26T14:00:00Z", until = "14:00" }, reply = Just (on26 10 10), want = "dk-9.2 · 1 of 4 stories done · 2 h worked · 25 min waiting on you · no estimate until the next story is done" }
                , { name = "blocked on other work, it is neither", given = { dispatch | standing = "blocked", waitingOn = "work" }, reply = Just (on26 10 10), want = "dk-9.2 · 1 of 4 stories done · 2 h worked · 25 min waiting on you · no estimate until the next story is done" }
                , { name = "working with its session gone, it is neither", given = { dispatch | stopped = True }, reply = Just (on26 10 10), want = "dk-9.2 · 1 of 4 stories done · 2 h worked · 25 min waiting on you · no estimate until the next story is done" }
                , { name = "a record timed after the last reply adds nothing", given = { dispatch | progress = Just { figures | timedTo = on26 10 11 } }, reply = Just (on26 10 10), want = "dk-9.2 · 1 of 4 stories done · 2 h worked · 25 min waiting on you · no estimate until the next story is done" }
                , { name = "before a reply is timed nothing is added", given = dispatch, reply = Nothing, want = "dk-9.2 · 1 of 4 stories done · 2 h worked · 25 min waiting on you" }
                , { name = "done, it names no step and adds nothing", given = { dispatch | standing = "done", progress = Just { figures | storiesDone = 4, storyTimes = [ 3600 ] } }, reply = Just (on26 10 10), want = "4 of 4 stories done · 2 h worked · 25 min waiting on you" }
                , { name = "in the feature review it names that step", given = { dispatch | progress = Just { figures | storiesDone = 4, lastStep = "feature review round 1", worked = 17400, waited = 0 } }, reply = Just (on26 10 10), want = "feature review round 1 · 4 of 4 stories done · 5 h worked · no estimate: none of its stories was timed" }
                , { name = "with no last step it starts at the stories done", given = { dispatch | progress = Just { figures | lastStep = "" } }, reply = Just (on26 10 10), want = "1 of 4 stories done · 2 h 10 min worked · 25 min waiting on you · no estimate until the next story is done" }
                , { name = "under a minute worked is 0 min, and no wait is left out", given = doneAfter 59 0, reply = Just (on26 10 10), want = "1 of 1 story done · 0 min worked" }
                , { name = "minutes are whole ones, and a wait under a minute is left out", given = doneAfter 2159 59, reply = Just (on26 10 10), want = "1 of 1 story done · 35 min worked" }
                , { name = "a whole hour has no minutes, and a wait of a minute shows", given = doneAfter 3600 60, reply = Just (on26 10 10), want = "1 of 1 story done · 1 h worked · 1 min waiting on you" }
                , { name = "hours run past a day", given = doneAfter 93900 7500, reply = Just (on26 10 10), want = "1 of 1 story done · 26 h 5 min worked · 2 h 5 min waiting on you" }
                ]
            )
        , describe "ends with when it should be ready to land, at the pace of its finished stories"
            (lastPart
                [ { name = "two stories timed, the range runs from the faster pace to the slower", given = timed { recordedAt = on26 12 0, done = 2, stories = 4, times = [ 3000, 4200 ], worked = 7800 }, offset = 0, reply = Just (on26 12 0), want = "2 of 4 stories done · 2 h 10 min worked · ready to land about 14:20 to 15:30, if the feature review takes no longer than a story" }
                , { name = "one story timed, the far end is one and a half times the near", given = timed { recordedAt = on26 12 0, done = 1, stories = 4, times = [ 3600 ], worked = 4200 }, offset = 0, reply = Just (on26 12 0), want = "1 of 4 stories done · 1 h 10 min worked · ready to land about 15:50 to 17:45, if the feature review takes no longer than a story" }
                , { name = "the story at hand has run past the one timed, none of it is left", given = timed { recordedAt = on26 12 0, done = 1, stories = 4, times = [ 3600 ], worked = 9000 }, offset = 0, reply = Just (on26 12 0), want = "1 of 4 stories done · 2 h 30 min worked · ready to land about 15:00 to 16:30, if the feature review takes no longer than a story" }
                , { name = "stories far apart, the slower pace sets the far end", given = timed { recordedAt = on26 12 0, done = 2, stories = 4, times = [ 1800, 5400 ], worked = 7200 }, offset = 0, reply = Just (on26 12 0), want = "2 of 4 stories done · 2 h worked · ready to land about 13:30 to 16:30, if the feature review takes no longer than a story" }
                , { name = "the story at hand has run past the slowest one timed, the far end counts only the stories after it", given = timed { recordedAt = on26 12 0, done = 2, stories = 4, times = [ 1800, 5400 ], worked = 14400 }, offset = 0, reply = Just (on26 12 0), want = "2 of 4 stories done · 4 h worked · ready to land about 13:00 to 15:00, if the feature review takes no longer than a story" }
                , { name = "the near end is rounded down to 5 minutes and the far end up", given = timed { recordedAt = on26 12 0, done = 1, stories = 1, times = [ 1010 ], worked = 1010 }, offset = 0, reply = Just (on26 12 0), want = "1 of 1 story done · 16 min worked · ready to land about 12:15 to 12:30, if the feature review takes no longer than a story" }
                , { name = "every story done, the one at hand is the feature review", given = timed { recordedAt = on26 12 0, done = 4, stories = 4, times = [ 3000, 4200, 3600, 3000 ], worked = 14400 }, offset = 0, reply = Just (on26 12 0), want = "4 of 4 stories done · 4 h worked · ready to land about 12:40 to 13:00, if the feature review takes no longer than a story" }
                , { name = "a second short of the slowest story, the far end is still 5 minutes on", given = timed { recordedAt = on26 12 0, done = 4, stories = 4, times = [ 3000, 4200, 3600, 3000 ], worked = 17999 }, offset = 0, reply = Just (on26 12 0), want = "4 of 4 stories done · 4 h 59 min worked · ready to land about 12:00 to 12:05, if the feature review takes no longer than a story" }
                , { name = "a far end past midnight is tomorrow", given = timed { recordedAt = on26 19 0, done = 1, stories = 4, times = [ 3600 ], worked = 4200 }, offset = 0, reply = Just (on26 19 0), want = "1 of 4 stories done · 1 h 10 min worked · ready to land about 22:50 to tomorrow 00:45, if the feature review takes no longer than a story" }
                , { name = "both ends past midnight are tomorrow", given = timed { recordedAt = on26 22 0, done = 1, stories = 4, times = [ 3600 ], worked = 4200 }, offset = 0, reply = Just (on26 22 0), want = "1 of 4 stories done · 1 h 10 min worked · ready to land about tomorrow 01:50 to tomorrow 03:45, if the feature review takes no longer than a story" }
                , { name = "ends after tomorrow are written with their date", given = timed { recordedAt = on26 22 0, done = 1, stories = 28, times = [ 3600 ], worked = 4200 }, offset = 0, reply = Just (on26 22 0), want = "1 of 28 stories done · 1 h 10 min worked · ready to land about 28 Dec 01:50 to 28 Dec 15:45, if the feature review takes no longer than a story" }
                , { name = "a far end rounded up to midnight is tomorrow", given = timed { recordedAt = on26 23 57, done = 4, stories = 4, times = [ 3000, 4200, 3600, 3000 ], worked = 17999 }, offset = 0, reply = Just (on26 23 57), want = "4 of 4 stories done · 4 h 59 min worked · ready to land about 23:55 to tomorrow 00:00, if the feature review takes no longer than a story" }
                , { name = "it is the clock time that is rounded, not the time left", given = timed { recordedAt = on26 12 3, done = 2, stories = 4, times = [ 3000, 4200 ], worked = 7800 }, offset = 0, reply = Just (on26 12 3), want = "2 of 4 stories done · 2 h 10 min worked · ready to land about 14:20 to 15:35, if the feature review takes no longer than a story" }
                , { name = "worked less than the finished stories took, the story at hand has had no time", given = timed { recordedAt = on26 12 0, done = 2, stories = 4, times = [ 3000, 4200 ], worked = 7000 }, offset = 0, reply = Just (on26 12 0), want = "2 of 4 stories done · 1 h 56 min worked · ready to land about 14:30 to 15:45, if the feature review takes no longer than a story" }
                , { name = "the time since the record counts towards the story at hand", given = timed { recordedAt = on26 11 50, done = 2, stories = 4, times = [ 3000, 4200 ], worked = 7200 }, offset = 0, reply = Just (on26 12 0), want = "2 of 4 stories done · 2 h 10 min worked · ready to land about 14:20 to 15:30, if the feature review takes no longer than a story" }
                , { name = "east of UTC, the times are of the next day there", given = timed { recordedAt = on26 12 0, done = 1, stories = 4, times = [ 3600 ], worked = 4200 }, offset = 600, reply = Just (on26 12 0), want = "1 of 4 stories done · 1 h 10 min worked · ready to land about tomorrow 01:50 to tomorrow 03:45, if the feature review takes no longer than a story" }
                , { name = "west of UTC, the last reply is still on the day before there", given = timed { recordedAt = on26 24 0, done = 1, stories = 4, times = [ 3600 ], worked = 4200 }, offset = -300, reply = Just (on26 24 0), want = "1 of 4 stories done · 1 h 10 min worked · ready to land about 22:50 to tomorrow 00:45, if the feature review takes no longer than a story" }
                , { name = "before a reply is timed there is no range", given = timed { recordedAt = on26 12 0, done = 2, stories = 4, times = [ 3000, 4200 ], worked = 7800 }, offset = 0, reply = Nothing, want = "2 of 4 stories done · 2 h 10 min worked" }
                ]
            )
        , describe "blocked, ends with the work left and no time of day"
            (lastPart
                [ { name = "on the owner", given = blockedOn "human" (timed { recordedAt = on26 12 0, done = 2, stories = 4, times = [ 3000, 4200 ], worked = 7800 }), offset = 0, reply = Just (on26 12 0), want = "2 of 4 stories done · 2 h 10 min worked · 2 h 20 min to 3 h 30 min of work left, if the feature review takes no longer than a story" }
                , { name = "until a time", given = blockedOn "2026-12-26T14:00:00Z" (timed { recordedAt = on26 12 0, done = 2, stories = 4, times = [ 3000, 4200 ], worked = 7800 }), offset = 0, reply = Just (on26 12 0), want = "2 of 4 stories done · 2 h 10 min worked · 2 h 20 min to 3 h 30 min of work left, if the feature review takes no longer than a story" }
                , { name = "on other work, and no time since the record counts", given = blockedOn "work" (timed { recordedAt = on26 11 0, done = 2, stories = 4, times = [ 3000, 4200 ], worked = 7800 }), offset = 0, reply = Just (on26 12 0), want = "2 of 4 stories done · 2 h 10 min worked · 2 h 20 min to 3 h 30 min of work left, if the feature review takes no longer than a story" }
                , { name = "with its session gone", given = gone (blockedOn "human" (timed { recordedAt = on26 12 0, done = 2, stories = 4, times = [ 3000, 4200 ], worked = 7800 })), offset = 0, reply = Just (on26 12 0), want = "2 of 4 stories done · 2 h 10 min worked · 2 h 20 min to 3 h 30 min of work left, if the feature review takes no longer than a story" }
                , { name = "the near end is rounded down to 5 minutes and the far end up", given = blockedOn "human" (timed { recordedAt = on26 12 0, done = 1, stories = 1, times = [ 1010 ], worked = 1010 }), offset = 0, reply = Just (on26 12 0), want = "1 of 1 story done · 16 min worked · 15 min to 30 min of work left, if the feature review takes no longer than a story" }
                , { name = "a whole hour has no minutes", given = blockedOn "human" (timed { recordedAt = on26 12 0, done = 4, stories = 4, times = [ 3000, 4200, 3600, 3000 ], worked = 14400 }), offset = 0, reply = Just (on26 12 0), want = "4 of 4 stories done · 4 h worked · 40 min to 1 h of work left, if the feature review takes no longer than a story" }
                , { name = "under 5 minutes left runs from 0 min", given = blockedOn "human" (timed { recordedAt = on26 12 0, done = 4, stories = 4, times = [ 3000, 4200, 3600, 3000 ], worked = 17999 }), offset = 0, reply = Just (on26 12 0), want = "4 of 4 stories done · 4 h 59 min worked · 0 min to 5 min of work left, if the feature review takes no longer than a story" }
                , { name = "before a reply is timed there is no work left", given = blockedOn "human" (timed { recordedAt = on26 12 0, done = 2, stories = 4, times = [ 3000, 4200 ], worked = 7800 }), offset = 0, reply = Nothing, want = "2 of 4 stories done · 2 h 10 min worked" }
                ]
            )
        , describe "with nothing to go by, ends by saying why"
            (lastPart
                [ { name = "working with no story done", given = timed { recordedAt = on26 12 0, done = 0, stories = 4, times = [], worked = 2100 }, offset = 0, reply = Just (on26 12 0), want = "0 of 4 stories done · 35 min worked · no estimate until the first story is done" }
                , { name = "blocked on the owner with no story done", given = blockedOn "human" (timed { recordedAt = on26 12 0, done = 0, stories = 4, times = [], worked = 2100 }), offset = 0, reply = Just (on26 12 0), want = "0 of 4 stories done · 35 min worked · no estimate until the first story is done" }
                , { name = "working with stories done and none timed", given = timed { recordedAt = on26 12 0, done = 2, stories = 4, times = [], worked = 2100 }, offset = 0, reply = Just (on26 12 0), want = "2 of 4 stories done · 35 min worked · no estimate until the next story is done" }
                , { name = "every story done and none timed", given = timed { recordedAt = on26 12 0, done = 4, stories = 4, times = [], worked = 2100 }, offset = 0, reply = Just (on26 12 0), want = "4 of 4 stories done · 35 min worked · no estimate: none of its stories was timed" }
                , { name = "working with its session gone", given = gone (timed { recordedAt = on26 12 0, done = 2, stories = 4, times = [ 3000, 4200 ], worked = 7800 }), offset = 0, reply = Just (on26 12 0), want = "2 of 4 stories done · 2 h 10 min worked · no estimate while it is stopped" }
                , { name = "the feature review as long as the slowest story and past the near end", given = timed { recordedAt = on26 12 0, done = 4, stories = 4, times = [ 3000, 4200, 3600, 3000 ], worked = 18000 }, offset = 0, reply = Just (on26 12 0), want = "4 of 4 stories done · 5 h worked · no estimate: the feature review is taking longer than any of its stories" }
                , { name = "a long feature review with its session gone says it is stopped", given = gone (timed { recordedAt = on26 12 0, done = 4, stories = 4, times = [ 3000, 4200, 3600, 3000 ], worked = 18000 }), offset = 0, reply = Just (on26 12 0), want = "4 of 4 stories done · 5 h worked · no estimate while it is stopped" }
                , { name = "a long feature review that is blocked still says it is long", given = blockedOn "human" (timed { recordedAt = on26 12 0, done = 4, stories = 4, times = [ 3000, 4200, 3600, 3000 ], worked = 18000 }), offset = 0, reply = Just (on26 12 0), want = "4 of 4 stories done · 5 h worked · no estimate: the feature review is taking longer than any of its stories" }
                ]
            )
        , describe "stands below the line, open or closed"
            (List.map
                (\row_ ->
                    test row_.name <|
                        \_ ->
                            WorkSection.unit (unitConfig row_.open) dispatch
                                |> Query.fromHtml
                                |> Query.children []
                                |> Expect.all
                                    (Query.count (Expect.equal (List.length row_.parts))
                                        :: List.indexedMap (\i part -> Query.index i >> Query.has [ part ]) row_.parts
                                    )
                )
                [ { name = "closed, after the line", open = False, parts = [ class "unit-line", dataPart "progress" ] }
                , { name = "open, between the line and the details", open = True, parts = [ class "unit-line", dataPart "progress", dataPart "details" ] }
                ]
            )
        , test "a press on it does nothing" <|
            \_ ->
                WorkSection.unit (unitConfig False) dispatch
                    |> Query.fromHtml
                    |> Query.find [ dataPart "progress" ]
                    |> Event.simulate Event.click
                    |> Event.toResult
                    |> Expect.err
        , describe "is not drawn"
            (List.map
                (\row_ ->
                    test row_.name <|
                        \_ ->
                            WorkSection.unit (unitConfig False) row_.given
                                |> Query.fromHtml
                                |> Query.hasNot [ dataPart "progress" ]
                )
                [ { name = "for a unit whose record has none", given = base }
                , { name = "for a landed unit, even with a record that has it", given = { dispatch | standing = "landed" } }
                ]
            )
        ]


startedSuite : Test
startedSuite =
    describe "an open unit's details say when the dispatch started, in the page's zone"
        (List.map
            (\row_ ->
                test row_.name <|
                    \_ ->
                        let
                            config : { open : Bool, onToggle : Msg, prefixes : List String, onBead : String -> Msg, onBeadHover : String -> RichView.Anchor -> Msg, onBeadLeave : Msg, connection : Connection.State }
                            config =
                                unitConfig True
                        in
                        WorkSection.unit { config | connection = repliedAt row_.offset (Just row_.reply) } { dispatch | progress = Just { figures | started = row_.started } }
                            |> Query.fromHtml
                            |> Query.find [ dataPart "details" ]
                            |> Query.find [ dataPart "started" ]
                            |> Query.has [ exactText row_.want ]
            )
            [ { name = "on the day of the last reply", offset = 0, started = on26 7 0, reply = on26 10 10, want = "started 07:00" }
            , { name = "the day before the last reply", offset = 0, started = on26 7 0, reply = on26 31 0, want = "started yesterday 07:00" }
            , { name = "east of UTC, on the next day there", offset = 600, started = on26 20 0, reply = on26 21 0, want = "started 06:00" }
            , { name = "west of UTC, on the day before there", offset = -300, started = on26 3 0, reply = on26 10 10, want = "started yesterday 22:00" }
            ]
            ++ [ test "a unit without progress shows no start" <|
                    \_ ->
                        openDetails base
                            |> Query.hasNot [ dataPart "started" ]
               ]
        )


row : Snapshot.Unit -> Query.Single Msg
row given =
    WorkSection.unit (unitConfig False) given
        |> Query.fromHtml
        |> Query.find [ class "unit-line" ]


enterEvent : Encode.Value
enterEvent =
    Encode.object
        [ ( "target"
          , Encode.object
                [ ( "offsetLeft", Encode.float 10 )
                , ( "offsetTop", Encode.float 20 )
                , ( "offsetHeight", Encode.float 16 )
                ]
          )
        ]


closed : Snapshot.Unit -> Html.Html Msg
closed given =
    WorkSection.unit (unitConfig False) given


session : String -> Int -> List (Html.Html Msg) -> Html.Html Msg
session label waiting units =
    WorkSection.workSession { label = label, status = "", marked = False, about = [], withoutDocket = False, waiting = waiting, units = units, onMessage = Nothing, messages = [], box = Nothing, note = Nothing }


project : String -> Html.Html Msg
project name =
    projectWith name [] False 0 []


projectWith : String -> List Snapshot.Unit -> Bool -> Int -> List ( String, Html.Html Msg ) -> Html.Html Msg
projectWith name units folded waiting sessions =
    WorkSection.workProject { name = name, units = units, folded = folded, waiting = waiting, inTerminal = False, idle = False, onToggle = Toggled, sessions = sessions }


unitIn : String -> String -> Snapshot.Unit
unitIn standing waitingOn =
    { base | standing = standing, waitingOn = waitingOn }


header : Html.Html Msg -> Query.Single Msg
header html =
    html |> Query.fromHtml |> Query.find [ dataPart "header" ]


base : Snapshot.Unit
base =
    { emptyUnit
        | standing = "working"
        , waitingOn = ""
        , until = ""
        , why = "a why"
        , stopped = False
        , session = "s-1a2b3c4d5e"
        , sessionName = "Docket dispatch"
        , progress = Nothing
    }


unit : String -> Snapshot.Unit
unit id =
    { base | unit = id }
