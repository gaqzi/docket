module ParkedHeldTest exposing (suite)

{-| A press records how the cards are drawn, and keeps a parked card open until
the mouse is released, so that the fold does not move what is being clicked. A
card just parked folds at once, as the page shows the park without waiting for
the server, and keeps its "Not sent yet" line through a press it lands in. When
the page listens for the press and its end, and which events count, are here
too; that the listeners are wired is steps in e2e/focus.spec.ts. A parked card
the owner answers shows its answer at once, so it never folds.
-}

import Board exposing (Status(..))
import Expect
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Sync
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, id, tag, text)


suite : Test
suite =
    describe "a parked card held open by a press"
        [ whatAPressHolds
        , heldCards
        , answeredWhileParked
        , listening
        , events
        , snapshots
        , keysEndAPress
        ]


whatAPressHolds : Test
whatAPressHolds =
    describe "which cards a press holds"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        modelAfter row.msgs
                            |> Expect.all
                                ((Main.pressesHeard >> .release >> Expect.equal row.release)
                                    :: List.map (\card -> cardIn card >> isInFull) row.full
                                    ++ List.map (\card -> cardIn card >> isFolded) row.folded
                                )
            )
            [ { name = "the focused parked card"
              , msgs = [ Main.CardFocused "c5", Main.PressStarted, Main.CardFocused "c3" ]
              , release = True
              , full = [ "c5" ]
              , folded = [ "c6" ]
              }
            , { name = "not a focused open card"
              , msgs = [ Main.CardFocused "c3", Main.PressStarted, changed [ parked "c3" ], Main.CardFocused "c2" ]
              , release = False
              , full = []
              , folded = [ "c3", "c5", "c6" ]
              }
            , { name = "none when nothing is focused"
              , msgs = [ Main.PressStarted ]
              , release = False
              , full = []
              , folded = [ "c5", "c6" ]
              }
            , { name = "not a card just parked, folded already"
              , msgs = [ Main.LaterPressed "c1", Main.PressStarted, parkLanded 1, changed [ parked "c1" ], Main.CardFocused "c3" ]
              , release = True
              , full = []
              , folded = [ "c1", "c5", "c6" ]
              }
            , { name = "the focused parked card beside one just parked"
              , msgs = [ Main.LaterPressed "c1", Main.CardFocused "c5", Main.PressStarted, Main.CardFocused "c3" ]
              , release = True
              , full = [ "c5" ]
              , folded = [ "c1", "c6" ]
              }
            , { name = "none once the press ends"
              , msgs = [ Main.LaterPressed "c1", Main.CardFocused "c5", Main.PressStarted, Main.CardFocused "c3", Main.PressEnded ]
              , release = False
              , full = []
              , folded = [ "c1", "c5", "c6" ]
              }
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
        , test "a card just parked is folded before its park lands" <|
            \_ ->
                cardIn "c1" (modelAfter [ Main.LaterPressed "c1" ])
                    |> Expect.all [ Query.has [ attribute (Html.Attributes.attribute "data-state" "parked") ], isFolded ]
        , test "its Not sent yet line stays when the park lands during a press" <|
            \_ ->
                cardIn "c1" (modelAfter parkLandsMidPress)
                    |> Query.has [ attribute (Html.Attributes.attribute "data-part" "unsent") ]
        , test "the line goes when that press ends" <|
            \_ ->
                cardIn "c1" (modelAfter (parkLandsMidPress ++ [ Main.PressEnded ]))
                    |> Query.hasNot [ attribute (Html.Attributes.attribute "data-part" "unsent") ]
        , test "a refusal that arrives during a press shows when it ends" <|
            \_ ->
                let
                    refusedMidPress : List Main.Msg
                    refusedMidPress =
                        [ Main.LaterPressed "c1", Main.PressStarted, Main.ChangeReplied "page-1:1" (Sync.Refused "thread c1 was withdrawn") ]
                in
                Expect.all
                    [ \_ -> cardIn "c1" (modelAfter refusedMidPress) |> Query.hasNot [ attribute (Html.Attributes.attribute "data-part" "refused") ]
                    , \_ -> cardIn "c1" (modelAfter (refusedMidPress ++ [ Main.PressEnded ])) |> Query.has [ attribute (Html.Attributes.attribute "data-part" "refused") ]
                    ]
                    ()
        , test "a refusal already shown stays through a press" <|
            \_ ->
                modelAfter
                    [ Main.LaterPressed "c1"
                    , Main.ChangeReplied "page-1:1" (Sync.Refused "thread c1 was withdrawn")
                    , Main.LaterPressed "c2"
                    , Main.PressStarted
                    ]
                    |> Expect.all
                        [ Main.pressesHeard >> .release >> Expect.equal True
                        , cardIn "c1" >> Query.has [ attribute (Html.Attributes.attribute "data-part" "refused") ]
                        ]
        , test "a card being sent keeps its options disabled through a press" <|
            \_ ->
                modelAfter [ Main.AnswerPressed "c1" "8080", Main.SendPressed "orm-post", Main.PressStarted ]
                    |> Expect.all
                        [ Main.pressesHeard >> .release >> Expect.equal True
                        , cardIn "c1"
                            >> Query.find [ class "options" ]
                            >> Query.findAll [ tag "button" ]
                            >> Expect.all
                                [ Query.count (Expect.equal 2)
                                , Query.each (Query.has [ attribute (Html.Attributes.disabled True) ])
                                ]
                        ]
        , test "both ends of a press are recorded for a report to replay" <|
            \_ ->
                modelAfter [ Main.PressStarted, Main.PressEnded ]
                    |> Main.messages
                    |> List.reverse
                    |> List.take 2
                    |> Expect.equal [ Main.PressEnded, Main.PressStarted ]
        ]


answeredWhileParked : Test
answeredWhileParked =
    describe "a parked card being answered"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        modelAfter row.msgs
                            |> cardIn "c5"
                            |> Expect.all
                                [ Query.has [ attribute (Html.Attributes.attribute "data-state" row.state) ]
                                , row.drawn
                                ]
            )
            [ { name = "stays open when answered by an option click, as the focus moves on"
              , msgs = answering
              , state = "answered, picked"
              , drawn = showsItsOptions
              }
            , { name = "stays open when answered by an option key, as the focus moves on"
              , msgs = [ Main.CardFocused "c5", Main.OptionKeyed "c5" "8080" ]
              , state = "answered, picked"
              , drawn = showsItsOptions
              }
            , { name = "stays open when answered with typed text by the Use button"
              , msgs = [ Main.CardFocused "c5", Main.TypedChanged "c5" "maybe", Main.TypedUsed "c5" ]
              , state = "answered, typed"
              , drawn = showsItsOptions
              }
            , { name = "stays open when answered with typed text by Enter"
              , msgs = [ Main.CardFocused "c5", Main.TypedChanged "c5" "maybe", Main.TypedKeyed "c5" ]
              , state = "answered, typed"
              , drawn = showsItsOptions
              }
            , { name = "is folded when the Use button sends nothing for blank text"
              , msgs = [ Main.CardFocused "c5", Main.TypedChanged "c5" "  ", Main.TypedUsed "c5", Main.CardFocused "c3" ]
              , state = "parked"
              , drawn = isFolded
              }
            , { name = "is folded when Enter sends nothing for blank text"
              , msgs = [ Main.CardFocused "c5", Main.TypedChanged "c5" "  ", Main.TypedKeyed "c5", Main.CardFocused "c3" ]
              , state = "parked"
              , drawn = isFolded
              }
            , { name = "is folded again when docket refuses the answer"
              , msgs = answering ++ [ Main.ChangeReplied "page-1:1" (Sync.Refused "thread c5 was sent") ]
              , state = "parked"
              , drawn = isFolded
              }
            , { name = "is folded at once when parked again before the answer lands"
              , msgs = [ Main.CardFocused "c5", Main.AnswerPressed "c5" "8080", Main.LaterPressed "c5", Main.CardFocused "c3" ]
              , state = "parked"
              , drawn = isFolded
              }
            ]
        )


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
            , { name = "a press while a park is on its way, as its line goes when it lands", msgs = [ Main.LaterPressed "c1" ], start = True, release = False }
            , { name = "no press once that park has landed and the focus has moved on", msgs = [ Main.LaterPressed "c1", parkLanded 1, changed [ parked "c1" ] ], start = False, release = False }
            , { name = "a press while a parked card's answer is on its way", msgs = answering, start = True, release = False }
            , { name = "no press once that answer has landed", msgs = answering ++ [ parkLanded 1, changed [ answered "c5" ] ], start = False, release = False }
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
        [ test "brings back how the press found the cards, a typed answer included" <|
            \_ ->
                let
                    model : Main.Model
                    model =
                        modelAfter
                            [ Main.TypedChanged "c2" "maybe"
                            , Main.TypedUsed "c2"
                            , Main.LaterPressed "c1"
                            , Main.CardFocused "c5"
                            , Main.PressStarted
                            ]
                in
                model
                    |> Main.encodeModel
                    |> Decode.decodeValue Main.modelDecoder
                    |> Result.map (\m -> ( m.pressed /= Nothing, m.pressed == model.pressed ))
                    |> Expect.equal (Ok ( True, True ))
        , test "has no pressed key outside a press" <|
            \_ ->
                modelAfter []
                    |> Main.encodeModel
                    |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                    |> Result.map (List.map Tuple.first >> List.filter (\key -> key == "pressed"))
                    |> Expect.equal (Ok [])
        , test "saved before presses were recorded reads none" <|
            \_ ->
                modelAfter [ Main.CardFocused "c5", Main.PressStarted ]
                    |> Main.encodeModel
                    |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                    |> Result.map (List.filter (\( key, _ ) -> key /= "pressed") >> Encode.object)
                    |> Result.andThen (Decode.decodeValue Main.modelDecoder)
                    |> Result.map .pressed
                    |> Expect.equal (Ok Nothing)
        ]


keysEndAPress : Test
keysEndAPress =
    describe "a card key ends a press under way, and a click or a reply does not"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        modelAfter (pressedAway ++ row.msgs)
                            |> Expect.all
                                ((Main.pressesHeard >> .release >> Expect.equal row.release)
                                    :: List.map (\card -> cardIn card >> isInFull) row.full
                                    ++ List.map (\card -> cardIn card >> isFolded) row.folded
                                )
            )
            [ { name = "a key that moves the focus to a folded parked card shows it in full"
              , msgs = [ Main.CardMoved "c6" ]
              , release = False
              , full = [ "c6" ]
              , folded = [ "c5" ]
              }
            , { name = "typing by key in the parked card moved to has its field on the page"
              , msgs = [ Main.CardMoved "c6", Main.TypeKeyed "c6" ]
              , release = False
              , full = [ "c6" ]
              , folded = [ "c5" ]
              }
            , { name = "the key that starts typing"
              , msgs = [ Main.TypeKeyed "c3" ]
              , release = False
              , full = []
              , folded = [ "c5", "c6" ]
              }
            , { name = "an option key"
              , msgs = [ Main.OptionKeyed "c1" "8080" ]
              , release = False
              , full = []
              , folded = [ "c5", "c6" ]
              }
            , { name = "the park key"
              , msgs = [ Main.ParkKeyed "c1" ]
              , release = False
              , full = []
              , folded = [ "c5", "c6" ]
              }
            , { name = "Enter in an answer field"
              , msgs = [ Main.TypedKeyed "c3" ]
              , release = False
              , full = []
              , folded = [ "c5", "c6" ]
              }
            , { name = "the undo key"
              , msgs = [ Main.UndoKeyed ]
              , release = False
              , full = []
              , folded = [ "c5", "c6" ]
              }
            , { name = "not an option clicked"
              , msgs = [ Main.AnswerPressed "c1" "8080" ]
              , release = True
              , full = [ "c5" ]
              , folded = [ "c6" ]
              }
            , { name = "not the park button"
              , msgs = [ Main.LaterPressed "c1" ]
              , release = True
              , full = [ "c5" ]
              , folded = [ "c6" ]
              }
            , { name = "not the Use button"
              , msgs = [ Main.TypedChanged "c1" "maybe", Main.TypedUsed "c1" ]
              , release = True
              , full = [ "c5" ]
              , folded = [ "c6" ]
              }
            , { name = "not a click into an answer field"
              , msgs = [ Main.FieldFocused "c2" ]
              , release = True
              , full = [ "c5" ]
              , folded = [ "c6" ]
              }
            ]
        )


{-| c5 is focused when the mouse goes down, and the press focuses c3.
-}
pressedAway : List Main.Msg
pressedAway =
    [ Main.CardFocused "c5", Main.PressStarted, Main.CardFocused "c3" ]


{-| c1 is parked, and the park lands while the mouse is down.
-}
parkLandsMidPress : List Main.Msg
parkLandsMidPress =
    [ Main.LaterPressed "c1", Main.PressStarted, parkLanded 1, changed [ parked "c1" ] ]


{-| The reply that takes the page's change of that number.
-}
parkLanded : Int -> Main.Msg
parkLanded number =
    Main.ChangeReplied ("page-1:" ++ String.fromInt number) (Sync.Landed 2)


{-| The focused c5 is answered with an option, and the focus is then on the open
c3; no reply has arrived.
-}
answering : List Main.Msg
answering =
    [ Main.CardFocused "c5", Main.AnswerPressed "c5" "8080", Main.CardFocused "c3" ]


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


showsItsOptions : Query.Single msg -> Expect.Expectation
showsItsOptions =
    Expect.all
        [ Query.find [ class "options" ] >> Query.findAll [ tag "button" ] >> Query.count (Expect.equal 2)
        , Query.hasNot [ text "Set aside" ]
        ]


mouse : String -> Int -> Encode.Value
mouse field value =
    Encode.object [ ( field, Encode.int value ) ]


open : String -> Board.Card
open cardId =
    let
        card : Board.Card
        card =
            Fixtures.card
    in
    { card | id = cardId }


parked : String -> Board.Card
parked cardId =
    let
        card : Board.Card
        card =
            open cardId
    in
    { card | status = Later }


answered : String -> Board.Card
answered cardId =
    let
        card : Board.Card
        card =
            open cardId
    in
    { card | status = Answered, answer = "8080" }


session : List Board.Card -> Board.Session
session cards =
    { session = "orm-post", project = "/home/ba/workspace/blog", cards = cards, waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] }


loaded : Int -> List Board.Card -> Main.Msg
loaded seq cards =
    Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = seq, home = "/home/ba", running = [], prefixes = [], units = [], sessions = [ session cards ] })


changed : List Board.Card -> Main.Msg
changed cards =
    Main.BoardChanged Nothing { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = "/home/ba", running = [], prefixes = [], units = [], sessions = [ session cards ] }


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
