module ParkedHeldTest exposing (suite)

{-| A press keeps a parked card open until the mouse is released, so that the
fold does not move what is being clicked: the focused parked card. A card
just parked folds at once, before any press, as the page shows the park without
waiting for the server. When the page listens for the press and its end, and
which events count, are here too; that the listeners are wired is steps in
e2e/focus.spec.ts.
-}

import Board exposing (Status(..))
import Expect
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Set
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, id, tag, text)


suite : Test
suite =
    describe "a parked card held open by a press"
        [ whatAPressHolds
        , heldCards
        , listening
        , events
        , snapshots
        ]


whatAPressHolds : Test
whatAPressHolds =
    describe "which cards a press holds"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        modelAfter row.msgs
                            |> .held
                            |> Set.toList
                            |> Expect.equal row.want
            )
            [ { name = "the focused parked card", msgs = [ Main.CardFocused "c5", Main.PressStarted ], want = [ "c5" ] }
            , { name = "not a focused open card", msgs = [ Main.CardFocused "c3", Main.PressStarted ], want = [] }
            , { name = "none when nothing is focused", msgs = [ Main.PressStarted ], want = [] }
            , { name = "not a card just parked, folded already", msgs = [ Main.LaterPressed "c1", Main.PressStarted ], want = [] }
            , { name = "the focused parked card beside one just parked", msgs = [ Main.LaterPressed "c1", Main.CardFocused "c5", Main.PressStarted ], want = [ "c5" ] }
            , { name = "none once the press ends", msgs = [ Main.LaterPressed "c1", Main.CardFocused "c5", Main.PressStarted, Main.PressEnded ], want = [] }
            ]
        )


heldCards : Test
heldCards =
    describe "a held card"
        [ test "it has neither the focused place nor its keycaps, and takes no click itself" <|
            \_ ->
                cardIn "c5" (modelAfter pressedAway)
                    |> Expect.all
                        [ Query.has [ attribute (Html.Attributes.attribute "data-place" "none") ]
                        , Query.hasNot [ attribute (Html.Attributes.attribute "data-piece" "keycap") ]
                        , Event.simulate Event.click >> Event.toResult >> Expect.err
                        ]
        , test "it folds when the press ends" <|
            \_ ->
                cardIn "c5" (modelAfter (pressedAway ++ [ Main.PressEnded ]))
                    |> isFolded
        , test "a press holds no parked card that is not focused" <|
            \_ ->
                cardIn "c6" (modelAfter pressedAway)
                    |> isFolded
        , test "a card just parked is folded before its park lands" <|
            \_ ->
                cardIn "c1" (modelAfter [ Main.LaterPressed "c1" ])
                    |> Expect.all [ Query.has [ attribute (Html.Attributes.attribute "data-state" "parked") ], isFolded ]
        , test "it stays folded when the park lands during a press" <|
            \_ ->
                cardIn "c1" (modelAfter parkLandsMidPress)
                    |> isFolded
        , test "both ends of a press are recorded for a report to replay" <|
            \_ ->
                modelAfter [ Main.PressStarted, Main.PressEnded ]
                    |> Main.messages
                    |> List.reverse
                    |> List.take 2
                    |> Expect.equal [ Main.PressEnded, Main.PressStarted ]
        ]


listening : Test
listening =
    describe "what the page listens for"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        modelAfter row.msgs
                            |> Main.pressesHeard
                            |> Expect.equal { start = row.start, release = row.release }
            )
            [ { name = "nothing on a fresh board", msgs = [], start = False, release = False }
            , { name = "nothing while an open card is focused", msgs = [ Main.CardFocused "c3" ], start = False, release = False }
            , { name = "nothing for a parked card that is folded", msgs = [ Main.CardFocused "c5", Main.CardFocused "c3" ], start = False, release = False }
            , { name = "a press while a parked card is focused", msgs = [ Main.CardFocused "c5" ], start = True, release = False }
            , { name = "no press for a park on its way, as its card has folded", msgs = [ Main.LaterPressed "c1" ], start = False, release = False }
            , { name = "no press once that park has landed and the focus has moved on", msgs = [ Main.LaterPressed "c1", changed [ parked "c1" ] ], start = False, release = False }
            , { name = "the release while a card is held", msgs = pressedAway, start = False, release = True }
            , { name = "no release once the press has ended", msgs = pressedAway ++ [ Main.PressEnded ], start = False, release = False }
            , { name = "no release after a press that held nothing", msgs = [ Main.CardFocused "c3", Main.PressStarted ], start = False, release = False }
            ]
        )


events : Test
events =
    describe "which mouse events count"
        [ test "a press of the primary button starts a hold" <|
            \_ ->
                Decode.decodeValue Main.pressDecoder (mouse "button" 0)
                    |> Expect.equal (Ok Main.PressStarted)
        , test "a press of the middle button holds nothing" <|
            \_ ->
                Decode.decodeValue Main.pressDecoder (mouse "button" 1)
                    |> Expect.err
        , test "a press of the right button holds nothing" <|
            \_ ->
                Decode.decodeValue Main.pressDecoder (mouse "button" 2)
                    |> Expect.err
        , test "a move with no button down ends a hold" <|
            \_ ->
                Decode.decodeValue Main.strayMoveDecoder (mouse "buttons" 0)
                    |> Expect.equal (Ok Main.PressEnded)
        , test "a move with the primary button down ends nothing" <|
            \_ ->
                Decode.decodeValue Main.strayMoveDecoder (mouse "buttons" 1)
                    |> Expect.err
        ]


snapshots : Test
snapshots =
    describe "a snapshot"
        [ test "brings back the held cards" <|
            \_ ->
                modelAfter [ Main.CardFocused "c5", Main.PressStarted ]
                    |> Main.encodeModel
                    |> Decode.decodeValue Main.modelDecoder
                    |> Result.map (\m -> Set.toList m.held)
                    |> Expect.equal (Ok [ "c5" ])
        , test "has no held key when none is held" <|
            \_ ->
                modelAfter []
                    |> Main.encodeModel
                    |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                    |> Result.map (List.map Tuple.first >> List.filter (\key -> key == "held"))
                    |> Expect.equal (Ok [])
        , test "saved before cards were held reads none held" <|
            \_ ->
                modelAfter [ Main.CardFocused "c5", Main.PressStarted ]
                    |> Main.encodeModel
                    |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                    |> Result.map (List.filter (\( key, _ ) -> key /= "held") >> Encode.object)
                    |> Result.andThen (Decode.decodeValue Main.modelDecoder)
                    |> Result.map (\m -> Set.toList m.held)
                    |> Expect.equal (Ok [])
        ]


{-| c5 is focused when the mouse goes down, and the press focuses c3.
-}
pressedAway : List Main.Msg
pressedAway =
    [ Main.CardFocused "c5", Main.PressStarted, Main.CardFocused "c3" ]


{-| c1 is parked, and the board shows it while the mouse is down.
-}
parkLandsMidPress : List Main.Msg
parkLandsMidPress =
    [ Main.LaterPressed "c1", Main.PressStarted, changed [ parked "c1" ] ]


isFolded : Query.Single msg -> Expect.Expectation
isFolded =
    Expect.all
        [ Query.has [ class "hint-touch" ]
        , Query.hasNot [ class "options" ]
        , Query.hasNot [ tag "textarea" ]
        ]


isInFull : Query.Single msg -> Expect.Expectation
isInFull =
    Expect.all
        [ Query.find [ class "options" ] >> Query.findAll [ tag "button" ] >> Query.count (Expect.equal 2)
        , Query.has [ tag "textarea" ]
        , Query.hasNot [ text "Set aside" ]
        ]


mouse : String -> Int -> Encode.Value
mouse field value =
    Encode.object [ ( field, Encode.int value ) ]


open : String -> Board.Card
open cardId =
    let
        card =
            Fixtures.card
    in
    { card | id = cardId }


parked : String -> Board.Card
parked cardId =
    let
        card =
            open cardId
    in
    { card | status = Later }


session : List Board.Card -> Board.Session
session cards =
    { session = "orm-post", project = "/home/ba/workspace/blog", cards = cards }


loaded : Int -> List Board.Card -> Main.Msg
loaded seq cards =
    Main.BoardLoaded Nothing (Ok { undo = Nothing, seq = seq, home = "/home/ba", prefixes = [], units = [], sessions = [ session cards ] })


changed : List Board.Card -> Main.Msg
changed cards =
    Main.BoardChanged Nothing { undo = Nothing, seq = 2, home = "/home/ba", prefixes = [], units = [], sessions = [ session cards ] }


{-| The open c1, c2 and c3, and the parked c5 and c6, after the messages.
-}
modelAfter : List Main.Msg -> Main.Model
modelAfter msgs =
    (loaded 1 [ open "c1", open "c2", open "c3", parked "c5", parked "c6" ] :: msgs)
        |> List.foldl (\msg model -> Main.update msg model |> Tuple.first) Fixtures.fresh


cardIn : String -> Main.Model -> Query.Single Main.Msg
cardIn card model =
    Main.view model
        |> Query.fromHtml
        |> Query.find [ id ("card-" ++ card) ]
