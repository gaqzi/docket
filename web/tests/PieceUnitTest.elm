module PieceUnitTest exposing (suite)

import Board
import Expect
import Html
import Html.Attributes
import Piece
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, exactText, tag, text)


type Msg
    = Toggled


suite : Test
suite =
    describe "the work pieces"
        [ workSuite
        , projectSuite
        , sessionSuite
        , lineSuite
        , iconSuite
        , detailsSuite
        ]


workSuite : Test
workSuite =
    describe "Piece.work"
        [ test "the work section is a section with id work, data-piece work and data-state default" <|
            \_ ->
                Piece.work { projects = [] }
                    |> Query.fromHtml
                    |> Query.has
                        [ tag "section"
                        , attribute (Html.Attributes.id "work")
                        , dataPiece "work"
                        , dataState "default"
                        ]
        , test "the Work heading comes first, then the projects in the given order" <|
            \_ ->
                Piece.work { projects = [ project "docket", project "shop" ] }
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
                Piece.workProject { name = "docket", sessions = [ session "Docket dispatch" 0 [], session "s-9f8e7d" 0 [] ] }
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.has [ dataPiece "work-project" ]
                        , Query.find [ dataPart "name" ] >> Query.has [ exactText "docket" ]
                        , Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "work-session" ] >> Query.index 0 >> Query.find [ dataPart "label" ] >> Query.has [ exactText "Docket dispatch" ]
                        , Query.findAll [ dataPiece "work-session" ] >> Query.index 1 >> Query.find [ dataPart "label" ] >> Query.has [ exactText "s-9f8e7d" ]
                        ]
        ]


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
        , test "a session with one waiting ask says 1 ask waiting" <|
            \_ ->
                session "Docket dispatch" 1 []
                    |> Query.fromHtml
                    |> Query.find [ dataPart "waiting" ]
                    |> Query.has [ exactText "1 ask waiting" ]
        , test "a session with two waiting asks says 2 asks waiting" <|
            \_ ->
                session "Docket dispatch" 2 []
                    |> Query.fromHtml
                    |> Query.find [ dataPart "waiting" ]
                    |> Query.has [ exactText "2 asks waiting" ]
        ]


lineSuite : Test
lineSuite =
    describe "a unit's line"
        [ test "a closed unit is one button line holding the icon, id and title, and no details" <|
            \_ ->
                Piece.unit { open = False, onToggle = Toggled } { base | unit = "dk-2", title = "Report drop area", branch = "worktree-dk-2" }
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.has [ dataPiece "unit" ]
                        , Query.find [ dataPart "line" ] >> Query.has [ tag "button" ]
                        , Query.find [ dataPart "line" ] >> Query.find [ dataPart "icon" ] >> Query.has [ exactText "▶" ]
                        , Query.find [ dataPart "line" ] >> Query.find [ dataPart "id" ] >> Query.has [ exactText "dk-2" ]
                        , Query.find [ dataPart "line" ] >> Query.find [ dataPart "title" ] >> Query.has [ exactText "Report drop area" ]
                        , Query.hasNot [ dataPart "details" ]
                        ]
        , test "the line does not show the branch, nor the project" <|
            \_ ->
                Piece.unit { open = False, onToggle = Toggled } { base | standing = "done", branch = "worktree-dk-2", land = "Land dk-2?", project = "/work/p" }
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.hasNot [ text "worktree-dk-2" ]
                        , Query.hasNot [ dataPart "project" ]
                        ]
        , test "a closed line says aria-expanded false" <|
            \_ ->
                Piece.unit { open = False, onToggle = Toggled } base
                    |> Query.fromHtml
                    |> Query.find [ dataPart "line" ]
                    |> Query.has [ attribute (Html.Attributes.attribute "aria-expanded" "false") ]
        , test "an open line says aria-expanded true" <|
            \_ ->
                Piece.unit { open = True, onToggle = Toggled } base
                    |> Query.fromHtml
                    |> Query.find [ dataPart "line" ]
                    |> Query.has [ attribute (Html.Attributes.attribute "aria-expanded" "true") ]
        , test "a click on the line sends the toggle message" <|
            \_ ->
                Piece.unit { open = False, onToggle = Toggled } base
                    |> Query.fromHtml
                    |> Query.find [ dataPart "line" ]
                    |> Event.simulate Event.click
                    |> Event.expect Toggled
        , test "a click on an open line sends the toggle message too" <|
            \_ ->
                Piece.unit { open = True, onToggle = Toggled } base
                    |> Query.fromHtml
                    |> Query.find [ dataPart "line" ]
                    |> Event.simulate Event.click
                    |> Event.expect Toggled
        ]


iconSuite : Test
iconSuite =
    describe "a unit's icon, state and accessible name"
        (List.map
            (\{ name, given, state, icon, label } ->
                test name <|
                    \_ ->
                        Piece.unit { open = False, onToggle = Toggled } given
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
openDetails : Board.Unit -> Query.Single Msg
openDetails given =
    Piece.unit { open = True, onToggle = Toggled } given
        |> Query.fromHtml
        |> Query.find [ dataPart "details" ]


{-| The open unit's parts are the details' direct children, each carrying its data-part, in this order.
-}
drawsDetails : List String -> Board.Unit -> Expect.Expectation
drawsDetails names given =
    openDetails given
        |> Query.children []
        |> Expect.all
            (Query.count (Expect.equal (List.length names))
                :: List.indexedMap (\i name -> Query.index i >> Query.has [ dataPart name ]) names
            )


closed : Board.Unit -> Html.Html Msg
closed given =
    Piece.unit { open = False, onToggle = Toggled } given


session : String -> Int -> List (Html.Html Msg) -> Html.Html Msg
session label waiting units =
    Piece.workSession { label = label, waiting = waiting, units = units }


project : String -> Html.Html Msg
project name =
    Piece.workProject { name = name, sessions = [] }


base : Board.Unit
base =
    { unit = "dk-1"
    , project = "/work/p"
    , title = "A title"
    , standing = "working"
    , step = "a step"
    , waitingOn = ""
    , until = ""
    , why = "a why"
    , stopped = False
    , branch = ""
    , land = ""
    , leftovers = []
    , session = "s-1a2b3c4d5e"
    , sessionName = "Docket dispatch"
    }


unit : String -> Board.Unit
unit id =
    { base | unit = id }


dataPiece : String -> Selector
dataPiece name =
    attribute (Html.Attributes.attribute "data-piece" name)


dataState : String -> Selector
dataState name =
    attribute (Html.Attributes.attribute "data-state" name)


dataPart : String -> Selector
dataPart name =
    attribute (Html.Attributes.attribute "data-part" name)
