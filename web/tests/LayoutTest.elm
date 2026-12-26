module LayoutTest exposing (suite)

import Board exposing (Status(..))
import Dict exposing (Dict)
import Expect
import Fixtures
import Layout exposing (Layout)
import Test exposing (Test, describe, test)
import Time


suite : Test
suite =
    describe "Layout"
        [ test "is empty before any board arrives" <|
            \_ ->
                Layout.update [] Layout.empty
                    |> Expect.equal Layout.empty
        , fromEmptySuite
        , appearSuite
        , goneSuite
        , staySuite
        , noStackSuite
        , groupKeysSuite
        ]


noStackSuite : Test
noStackSuite =
    describe "a session with no card to show has no stack"
        (List.map
            (\( name, session ) ->
                test name <|
                    \_ ->
                        shownFrom [ session ]
                            |> Expect.equal []
            )
            [ ( "though docket started it", started [] )
            , ( "though docket started it, all its cards sent", started [ withStatus Sent "c1" "build" ] )
            , ( "though it is flagged as idle", flaggedIdle )
            ]
        )


started : List Board.Card -> Board.Session
started cards =
    let
        session : Board.Session
        session =
            post "s1" "/work/shop" cards
    in
    { session | firstPrompt = Just "fix it" }


flaggedIdle : Board.Session
flaggedIdle =
    let
        session : Board.Session
        session =
            post "s1" "/work/shop" []
    in
    { session | idleSince = Just (Time.millisToPosix 1798195320000) }


post : String -> String -> List Board.Card -> Board.Session
post sessionId project cards =
    { session = sessionId, project = project, cards = cards, waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] }


unsent : String -> String -> Board.Card
unsent id source =
    withStatus Open id source


withStatus : Status -> String -> String -> Board.Card
withStatus status id source =
    let
        base : Board.Card
        base =
            Fixtures.card
    in
    { base | id = id, source = source, status = status }


shownFrom : List Board.Session -> Layout
shownFrom sessions =
    Layout.update sessions Layout.empty


fromEmptySuite : Test
fromEmptySuite =
    describe "from Layout.empty"
        [ test "orders projects and stacks by first post and groups cards by source in order of first appearance" <|
            \_ ->
                shownFrom
                    [ post "s1" "/work/shop" [ unsent "c1" "build", unsent "c2" "deploy", unsent "c3" "build" ]
                    , post "s2" "/work/till" [ unsent "c4" "copy" ]
                    , post "s3" "/work/shop" [ unsent "c5" "release" ]
                    ]
                    |> Expect.equal
                        [ ( "/work/shop"
                          , [ ( "s1", [ ( "build", [ "c1", "c3" ] ), ( "deploy", [ "c2" ] ) ] )
                            , ( "s3", [ ( "release", [ "c5" ] ) ] )
                            ]
                          )
                        , ( "/work/till", [ ( "s2", [ ( "copy", [ "c4" ] ) ] ) ] )
                        ]
        , test "leaves out sent and withdrawn cards, and the sessions and projects left with none" <|
            \_ ->
                shownFrom
                    [ post "s2" "/work/till" [ withStatus Sent "c2" "copy" ]
                    , post "s5" "/work/shop" [ withStatus Withdrawn "c5" "release" ]
                    , post "s1" "/work/shop" [ withStatus Sent "c0" "build", unsent "c1" "build" ]
                    ]
                    |> Expect.equal
                        [ ( "/work/shop", [ ( "s1", [ ( "build", [ "c1" ] ) ] ) ] ) ]
        ]


appearSuite : Test
appearSuite =
    let
        shop : Layout
        shop =
            shownFrom
                [ post "s1" "/work/shop" [ unsent "c1" "build", unsent "c7" "deploy" ] ]
    in
    describe "what appears after the page opened"
        [ test "a lane goes after every lane shown, though the board lists it first" <|
            \_ ->
                Layout.update
                    [ post "s2" "/work/till" [ unsent "c3" "copy" ]
                    , post "s1" "/work/shop" [ unsent "c1" "build", unsent "c7" "deploy" ]
                    ]
                    shop
                    |> Expect.equal
                        [ ( "/work/shop", [ ( "s1", [ ( "build", [ "c1" ] ), ( "deploy", [ "c7" ] ) ] ) ] )
                        , ( "/work/till", [ ( "s2", [ ( "copy", [ "c3" ] ) ] ) ] )
                        ]
        , test "lanes that appear together go after those shown, among themselves in the board's order" <|
            \_ ->
                Layout.update
                    [ post "s4" "/work/cafe" [ unsent "c4" "flags" ]
                    , post "s1" "/work/shop" [ unsent "c1" "build", unsent "c7" "deploy" ]
                    , post "s2" "/work/till" [ unsent "c3" "copy" ]
                    ]
                    shop
                    |> List.map Tuple.first
                    |> Expect.equal [ "/work/shop", "/work/cafe", "/work/till" ]
        , test "a stack goes after every stack shown in its lane, though the board lists it first" <|
            \_ ->
                Layout.update
                    [ post "s5" "/work/shop" [ unsent "c6" "release" ]
                    , post "s1" "/work/shop" [ unsent "c1" "build", unsent "c7" "deploy" ]
                    ]
                    shop
                    |> Expect.equal
                        [ ( "/work/shop"
                          , [ ( "s1", [ ( "build", [ "c1" ] ), ( "deploy", [ "c7" ] ) ] )
                            , ( "s5", [ ( "release", [ "c6" ] ) ] )
                            ]
                          )
                        ]
        , test "a card of a source already shown higher opens a new group at the stack's end" <|
            \_ ->
                Layout.update
                    [ post "s1" "/work/shop" [ unsent "c1" "build", unsent "c8" "build", unsent "c7" "deploy" ] ]
                    shop
                    |> Expect.equal
                        [ ( "/work/shop"
                          , [ ( "s1", [ ( "build", [ "c1" ] ), ( "deploy", [ "c7" ] ), ( "build", [ "c8" ] ) ] ) ]
                          )
                        ]
        , test "a card of the source of the stack's last group joins that group" <|
            \_ ->
                Layout.update
                    [ post "s1" "/work/shop" [ unsent "c1" "build", unsent "c7" "deploy", unsent "c9" "deploy" ] ]
                    shop
                    |> Expect.equal
                        [ ( "/work/shop"
                          , [ ( "s1", [ ( "build", [ "c1" ] ), ( "deploy", [ "c7", "c9" ] ) ] ) ]
                          )
                        ]
        , test "a later card of a source joins the last group when it is the stack's last, not an earlier group of that source" <|
            \_ ->
                let
                    split : Layout
                    split =
                        Layout.update
                            [ post "s1" "/work/shop" [ unsent "c1" "build", unsent "c8" "build", unsent "c7" "deploy" ] ]
                            shop
                in
                Layout.update
                    [ post "s1" "/work/shop" [ unsent "c1" "build", unsent "c8" "build", unsent "c10" "build", unsent "c7" "deploy" ] ]
                    split
                    |> Expect.equal
                        [ ( "/work/shop"
                          , [ ( "s1", [ ( "build", [ "c1" ] ), ( "deploy", [ "c7" ] ), ( "build", [ "c8", "c10" ] ) ] ) ]
                          )
                        ]
        , test "a card of a source shown higher, not in the last group, opens another new group" <|
            \_ ->
                Layout.update
                    [ post "s1" "/work/shop" [ unsent "c1" "build", unsent "c7" "deploy", unsent "c11" "build", unsent "c12" "deploy" ] ]
                    (Layout.update
                        [ post "s1" "/work/shop" [ unsent "c1" "build", unsent "c7" "deploy", unsent "c11" "build" ] ]
                        shop
                    )
                    |> Expect.equal
                        [ ( "/work/shop"
                          , [ ( "s1"
                              , [ ( "build", [ "c1" ] ), ( "deploy", [ "c7" ] ), ( "build", [ "c11" ] ), ( "deploy", [ "c12" ] ) ]
                              )
                            ]
                          )
                        ]
        , test "cards that appear together are placed in the board's order, each against the stack as it stands after the ones before it" <|
            \_ ->
                Layout.update
                    [ post "s1" "/work/shop" [ unsent "c1" "build", unsent "c7" "deploy", unsent "cA" "build", unsent "cB" "deploy" ] ]
                    shop
                    |> Expect.equal
                        [ ( "/work/shop"
                          , [ ( "s1"
                              , [ ( "build", [ "c1" ] ), ( "deploy", [ "c7" ] ), ( "build", [ "cA" ] ), ( "deploy", [ "cB" ] ) ]
                              )
                            ]
                          )
                        ]
        , test "cards that appear together go after those shown, grouped by source in order of first appearance" <|
            \_ ->
                Layout.update
                    [ post "s1" "/work/shop" [ unsent "c13" "docs", unsent "c1" "build", unsent "c14" "lint", unsent "c15" "docs", unsent "c7" "deploy" ] ]
                    shop
                    |> Expect.equal
                        [ ( "/work/shop"
                          , [ ( "s1"
                              , [ ( "build", [ "c1" ] ), ( "deploy", [ "c7" ] ), ( "docs", [ "c13", "c15" ] ), ( "lint", [ "c14" ] ) ]
                              )
                            ]
                          )
                        ]
        ]


goneSuite : Test
goneSuite =
    let
        two : Layout
        two =
            shownFrom
                [ post "s1" "/work/shop" [ unsent "c1" "build", unsent "c7" "deploy" ]
                , post "s2" "/work/till" [ unsent "c3" "copy" ]
                ]
    in
    describe "what goes"
        [ test "a lane whose last unsent card is sent loses its place and returns after the lanes shown" <|
            \_ ->
                let
                    without : Layout
                    without =
                        Layout.update
                            [ post "s1" "/work/shop" [ withStatus Sent "c1" "build", withStatus Sent "c7" "deploy" ]
                            , post "s2" "/work/till" [ unsent "c3" "copy" ]
                            ]
                            two
                in
                Layout.update
                    [ post "s1" "/work/shop" [ unsent "c20" "build" ]
                    , post "s2" "/work/till" [ unsent "c3" "copy" ]
                    ]
                    without
                    |> List.map Tuple.first
                    |> Expect.equal [ "/work/till", "/work/shop" ]
        , test "a stack that goes returns after the stacks shown in its lane" <|
            \_ ->
                let
                    shown : Layout
                    shown =
                        shownFrom
                            [ post "s1" "/work/shop" [ unsent "c1" "build" ]
                            , post "s5" "/work/shop" [ unsent "c5" "release" ]
                            , post "s6" "/work/shop" [ unsent "c6" "docs" ]
                            ]

                    without : Layout
                    without =
                        Layout.update
                            [ post "s1" "/work/shop" [ withStatus Sent "c1" "build" ]
                            , post "s5" "/work/shop" [ unsent "c5" "release" ]
                            , post "s6" "/work/shop" [ unsent "c6" "docs" ]
                            ]
                            shown
                in
                Layout.update
                    [ post "s1" "/work/shop" [ unsent "c21" "build" ]
                    , post "s5" "/work/shop" [ unsent "c5" "release" ]
                    , post "s6" "/work/shop" [ unsent "c6" "docs" ]
                    ]
                    without
                    |> Expect.equal
                        [ ( "/work/shop"
                          , [ ( "s5", [ ( "release", [ "c5" ] ) ] )
                            , ( "s6", [ ( "docs", [ "c6" ] ) ] )
                            , ( "s1", [ ( "build", [ "c21" ] ) ] )
                            ]
                          )
                        ]
        , test "a group emptied by sending disappears, and a later card of its source opens a new group at the end" <|
            \_ ->
                let
                    shown : Layout
                    shown =
                        shownFrom [ post "s1" "/work/shop" [ unsent "c1" "build", unsent "c7" "deploy", unsent "c9" "lint" ] ]

                    without : Layout
                    without =
                        Layout.update
                            [ post "s1" "/work/shop" [ withStatus Sent "c1" "build", unsent "c7" "deploy", unsent "c9" "lint" ] ]
                            shown
                in
                Layout.update
                    [ post "s1" "/work/shop" [ unsent "c22" "build", unsent "c7" "deploy", unsent "c9" "lint" ] ]
                    without
                    |> Expect.equal
                        [ ( "/work/shop"
                          , [ ( "s1", [ ( "deploy", [ "c7" ] ), ( "lint", [ "c9" ] ), ( "build", [ "c22" ] ) ] ) ]
                          )
                        ]
        , test "a withdrawn card loses its place in its group" <|
            \_ ->
                Layout.update
                    [ post "s1" "/work/shop" [ withStatus Withdrawn "c1" "build", unsent "c2" "build" ] ]
                    (shownFrom [ post "s1" "/work/shop" [ unsent "c1" "build", unsent "c2" "build" ] ])
                    |> Expect.equal
                        [ ( "/work/shop", [ ( "s1", [ ( "build", [ "c2" ] ) ] ) ] ) ]
        ]


staySuite : Test
staySuite =
    describe "what stays"
        [ test "cards keep their places when their status changes to answered or later, whatever order the board lists them" <|
            \_ ->
                Layout.update
                    [ post "s1" "/work/shop" [ withStatus Later "c3" "build", withStatus Answered "c2" "build", unsent "c1" "build" ] ]
                    (shownFrom [ post "s1" "/work/shop" [ unsent "c1" "build", unsent "c2" "build", unsent "c3" "build" ] ])
                    |> Expect.equal
                        [ ( "/work/shop", [ ( "s1", [ ( "build", [ "c1", "c2", "c3" ] ) ] ) ] ) ]
        , test "lanes and stacks keep their places whatever order the board lists them" <|
            \_ ->
                Layout.update
                    [ post "s2" "/work/till" [ unsent "c3" "copy" ]
                    , post "s5" "/work/shop" [ unsent "c5" "release" ]
                    , post "s1" "/work/shop" [ unsent "c1" "build" ]
                    ]
                    (shownFrom
                        [ post "s1" "/work/shop" [ unsent "c1" "build" ]
                        , post "s5" "/work/shop" [ unsent "c5" "release" ]
                        , post "s2" "/work/till" [ unsent "c3" "copy" ]
                        ]
                    )
                    |> Expect.equal
                        [ ( "/work/shop"
                          , [ ( "s1", [ ( "build", [ "c1" ] ) ] ), ( "s5", [ ( "release", [ "c5" ] ) ] ) ]
                          )
                        , ( "/work/till", [ ( "s2", [ ( "copy", [ "c3" ] ) ] ) ] )
                        ]
        ]


{-| The group keys after the page has shown each of one session's card lists in turn.
-}
keysAfter : List (List Board.Card) -> Dict String String
keysAfter steps =
    List.foldl
        (\cards ( layout, keys ) ->
            let
                next : Layout
                next =
                    Layout.update [ post "s1" "/work/shop" cards ] layout
            in
            ( next, Layout.groupKeys keys next )
        )
        ( Layout.empty, Dict.empty )
        steps
        |> Tuple.second


groupKeysSuite : Test
groupKeysSuite =
    let
        row : { name : String, steps : List (List Board.Card), want : List ( String, String ) } -> Test
        row { name, steps, want } =
            test name <|
                \_ ->
                    keysAfter steps
                        |> Expect.equal (Dict.fromList want)
    in
    describe "groupKeys"
        (List.map row
            [ { name = "a new group takes its first card's id, shared by all its cards"
              , steps = [ [ unsent "c1" "build", unsent "c2" "build", unsent "c3" "deploy" ] ]
              , want = [ ( "c1", "c1" ), ( "c2", "c1" ), ( "c3", "c3" ) ]
              }
            , { name = "a group keeps its key when its first card goes and a card joins it, and the gone id is dropped"
              , steps =
                    [ [ unsent "c1" "build", unsent "c2" "build" ]
                    , [ unsent "c2" "build", unsent "c4" "build" ]
                    ]
              , want = [ ( "c2", "c1" ), ( "c4", "c1" ) ]
              }
            , { name = "two groups of one source in a stack have different keys"
              , steps =
                    [ [ unsent "c1" "build", unsent "c2" "deploy" ]
                    , [ unsent "c1" "build", unsent "c2" "deploy", unsent "c3" "build" ]
                    ]
              , want = [ ( "c1", "c1" ), ( "c2", "c2" ), ( "c3", "c3" ) ]
              }
            , { name = "the later group of a source keeps its key when the earlier one goes entirely"
              , steps =
                    [ [ unsent "c1" "build", unsent "c2" "deploy" ]
                    , [ unsent "c1" "build", unsent "c2" "deploy", unsent "c3" "build" ]
                    , [ unsent "c2" "deploy", unsent "c3" "build" ]
                    ]
              , want = [ ( "c2", "c2" ), ( "c3", "c3" ) ]
              }
            , { name = "a card that returns and opens a new group does not share its key with the group that was keyed by its id, which keeps it"
              , steps =
                    [ [ unsent "c1" "build", unsent "c2" "build" ]
                    , [ unsent "c2" "build", unsent "c3" "deploy" ]
                    , [ unsent "c1" "build", unsent "c2" "build", unsent "c3" "deploy" ]
                    ]
              , want = [ ( "c1", "c1'" ), ( "c2", "c1" ), ( "c3", "c3" ) ]
              }
            ]
        )
