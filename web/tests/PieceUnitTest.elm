module PieceUnitTest exposing (suite)

import Board
import Expect
import Html.Attributes
import Piece
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, exactText, tag)


suite : Test
suite =
    describe "Piece.unit and Piece.work"
        [ workSuite
        , stateSuite
        , partsSuite
        ]


workSuite : Test
workSuite =
    describe "Piece.work"
        [ test "the work section is a section with id work, data-piece work and data-state default" <|
            \_ ->
                Piece.work { units = [] }
                    |> Query.fromHtml
                    |> Query.has
                        [ tag "section"
                        , attribute (Html.Attributes.id "work")
                        , dataPiece "work"
                        , dataState "default"
                        ]
        , test "the Work heading comes first, then one unit piece per unit in the given order" <|
            \_ ->
                Piece.work { units = [ Piece.unit (unit "dk-1"), Piece.unit (unit "dk-2") ] }
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.children [] >> Query.index 0 >> Expect.all [ Query.has [ tag "h2", exactText "Work" ] ]
                        , Query.findAll [ dataPiece "unit" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "unit" ] >> Query.index 0 >> Query.find [ dataPart "id" ] >> Query.has [ exactText "dk-1" ]
                        , Query.findAll [ dataPiece "unit" ] >> Query.index 1 >> Query.find [ dataPart "id" ] >> Query.has [ exactText "dk-2" ]
                        ]
        ]


stateSuite : Test
stateSuite =
    describe "a unit's state and standing label"
        (List.map
            (\{ name, given, state, label } ->
                test name <|
                    \_ ->
                        Piece.unit given
                            |> Query.fromHtml
                            |> Expect.all
                                [ Query.has [ dataPiece "unit", dataState state ]
                                , Query.find [ dataPart "standing" ] >> Query.has [ exactText label ]
                                ]
            )
            [ { name = "working is working", given = { base | standing = "working" }, state = "working", label = "working" }
            , { name = "landed is landed", given = { base | standing = "landed" }, state = "landed", label = "landed" }
            , { name = "done is ready to land", given = { base | standing = "done" }, state = "ready to land", label = "ready to land" }
            , { name = "blocked waiting on the human is blocked on you", given = { base | standing = "blocked", waitingOn = "human" }, state = "blocked on you", label = "blocked on you" }
            , { name = "blocked with an until is blocked until it", given = { base | standing = "blocked", until = "14:30" }, state = "blocked until", label = "blocked until 14:30" }
            , { name = "blocked on you wins over an until", given = { base | standing = "blocked", waitingOn = "human", until = "14:30" }, state = "blocked on you", label = "blocked on you" }
            , { name = "blocked on neither is blocked", given = { base | standing = "blocked" }, state = "blocked", label = "blocked" }
            , { name = "a stopped unit is stopped whatever its standing", given = { base | standing = "working", stopped = True }, state = "stopped", label = "stopped" }
            , { name = "a stopped blocked-on-you unit is stopped", given = { base | standing = "blocked", waitingOn = "human", stopped = True }, state = "stopped", label = "stopped" }
            , { name = "an unknown standing is other, labelled with its text", given = { base | standing = "dreaming" }, state = "other", label = "dreaming" }
            , { name = "an empty standing is other, labelled unknown", given = { base | standing = "" }, state = "other", label = "unknown" }
            ]
        )


partsSuite : Test
partsSuite =
    describe "a unit's parts"
        [ test "a unit shows its id, project, title, standing, step and why in that order" <|
            \_ ->
                drawsParts [ "id", "project", "title", "standing", "step", "why" ] { base | unit = "dk-7", project = "/work/p", title = "Add pieces", standing = "working", step = "green", why = "to see standings" }
        , test "the parts hold the unit's own text" <|
            \_ ->
                Piece.unit { base | unit = "dk-7", project = "/work/p", title = "Add pieces", step = "green", why = "to see standings" }
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.find [ dataPart "id" ] >> Query.has [ exactText "dk-7" ]
                        , Query.find [ dataPart "project" ] >> Query.has [ exactText "/work/p" ]
                        , Query.find [ dataPart "title" ] >> Query.has [ exactText "Add pieces" ]
                        , Query.find [ dataPart "step" ] >> Query.has [ exactText "green" ]
                        , Query.find [ dataPart "why" ] >> Query.has [ exactText "to see standings" ]
                        ]
        , test "a ready to land unit adds its branch and land question after the why" <|
            \_ ->
                drawsParts [ "id", "project", "title", "standing", "step", "why", "branch", "land" ] { base | standing = "done", branch = "feat/x", land = "Land feat/x?" }
        , test "the branch and land parts hold their text" <|
            \_ ->
                Piece.unit { base | standing = "done", branch = "feat/x", land = "Land feat/x?" }
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.find [ dataPart "branch" ] >> Query.has [ exactText "feat/x" ]
                        , Query.find [ dataPart "land" ] >> Query.has [ exactText "Land feat/x?" ]
                        ]
        , test "an empty branch and an empty land draw no part" <|
            \_ ->
                Piece.unit { base | standing = "done", branch = "", land = "" }
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.hasNot [ dataPart "branch" ]
                        , Query.hasNot [ dataPart "land" ]
                        ]
        , test "a stopped unit adds a was part right after the standing, holding its underlying standing" <|
            \_ ->
                drawsParts [ "id", "project", "title", "standing", "was", "step", "why" ] { base | standing = "working", stopped = True }
        , test "a stopped unit's was part holds its underlying standing text" <|
            \_ ->
                Piece.unit { base | standing = "working", stopped = True }
                    |> Query.fromHtml
                    |> Query.find [ dataPart "was" ]
                    |> Query.has [ exactText "working" ]
        , test "a unit that is not stopped draws no was part" <|
            \_ ->
                Piece.unit base
                    |> Query.fromHtml
                    |> Query.hasNot [ dataPart "was" ]
        , test "a landed unit adds one leftover part per leftover, in order, after the why" <|
            \_ ->
                drawsParts [ "id", "project", "title", "standing", "step", "why", "leftover", "leftover" ] { base | standing = "landed", leftovers = [ "worktree kept", "branch kept" ] }
        , test "the leftover parts hold the leftovers' text" <|
            \_ ->
                Piece.unit { base | standing = "landed", leftovers = [ "worktree kept", "branch kept" ] }
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.findAll [ dataPart "leftover" ] >> Query.index 0 >> Query.has [ exactText "worktree kept" ]
                        , Query.findAll [ dataPart "leftover" ] >> Query.index 1 >> Query.has [ exactText "branch kept" ]
                        ]
        ]


{-| The unit's parts are its direct children, each carrying its data-part, in this order.
-}
drawsParts : List String -> Board.Unit -> Expect.Expectation
drawsParts names given =
    Piece.unit given
        |> Query.fromHtml
        |> Query.children []
        |> Expect.all
            (Query.count (Expect.equal (List.length names))
                :: List.indexedMap (\i name -> Query.index i >> Query.has [ dataPart name ]) names
            )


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
