module Threads.ParkedHeldTest exposing (suite)

{-| A press records how the cards are drawn, and keeps a parked card open until
the mouse is released, so that the fold does not move what is being clicked. A
card just parked folds at once, as the page shows the park without waiting for
the server, and keeps its "Not sent yet" line through a press it lands in. When
the page listens for the press and its end, and which events count, are here
too; that the listeners are wired is steps in e2e/threads/focus.spec.ts. A parked card
the owner answers shows its answer at once, so it never folds.
-}

import Expect
import Fixtures exposing (emptyBoard, emptySession)
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Page.Page as Page
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, id, tag, text)
import TestPage exposing (apply, viewing)
import TestQuery exposing (dataState)
import Threads.Press as Press
import Threads.Threads as Threads


suite : Test
suite =
    describe "a parked card held open by a press"
        [ whatAPressHolds
        , heldCards
        , answeredWhileParked
        , listening
        , events
        , savedPages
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
                                ((TestPage.pressesHeard >> .release >> Expect.equal row.release)
                                    :: List.map (\card -> cardIn card >> isInFull) row.full
                                    ++ List.map (\card -> cardIn card >> isFolded) row.folded
                                )
            )
            [ { name = "the focused parked card"
              , msgs = [ Page.ThreadsMsg (Threads.CardFocused "c5"), Page.PressMsg Press.PressStarted, Page.ThreadsMsg (Threads.CardFocused "c3") ]
              , release = True
              , full = [ "c5" ]
              , folded = [ "c6" ]
              }
            , { name = "not a focused open card"
              , msgs = [ Page.ThreadsMsg (Threads.CardFocused "c3"), Page.PressMsg Press.PressStarted, changed [ parked "c3" ], Page.ThreadsMsg (Threads.CardFocused "c2") ]
              , release = False
              , full = []
              , folded = [ "c3", "c5", "c6" ]
              }
            , { name = "none when nothing is focused"
              , msgs = [ Page.PressMsg Press.PressStarted ]
              , release = False
              , full = []
              , folded = [ "c5", "c6" ]
              }
            , { name = "not a card just parked, folded already"
              , msgs = [ Page.ThreadsMsg (Threads.LaterPressed "c1"), Page.PressMsg Press.PressStarted, parkLanded 1, changed [ parked "c1" ], Page.ThreadsMsg (Threads.CardFocused "c3") ]
              , release = True
              , full = []
              , folded = [ "c1", "c5", "c6" ]
              }
            , { name = "the focused parked card beside one just parked"
              , msgs = [ Page.ThreadsMsg (Threads.LaterPressed "c1"), Page.ThreadsMsg (Threads.CardFocused "c5"), Page.PressMsg Press.PressStarted, Page.ThreadsMsg (Threads.CardFocused "c3") ]
              , release = True
              , full = [ "c5" ]
              , folded = [ "c1", "c6" ]
              }
            , { name = "none once the press ends"
              , msgs = [ Page.ThreadsMsg (Threads.LaterPressed "c1"), Page.ThreadsMsg (Threads.CardFocused "c5"), Page.PressMsg Press.PressStarted, Page.ThreadsMsg (Threads.CardFocused "c3"), Page.PressMsg Press.PressEnded ]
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
                cardIn "c1" (modelAfter [ Page.ThreadsMsg (Threads.LaterPressed "c1") ])
                    |> Expect.all [ Query.has [ attribute (Html.Attributes.attribute "data-state" "parked") ], isFolded ]
        , test "its Not sent yet line stays when the park lands during a press" <|
            \_ ->
                cardIn "c1" (modelAfter parkLandsMidPress)
                    |> Query.has [ attribute (Html.Attributes.attribute "data-part" "unsent") ]
        , test "the line goes when that press ends" <|
            \_ ->
                cardIn "c1" (modelAfter (parkLandsMidPress ++ [ Page.PressMsg Press.PressEnded ]))
                    |> Query.hasNot [ attribute (Html.Attributes.attribute "data-part" "unsent") ]
        , test "a refusal that arrives during a press shows when it ends" <|
            \_ ->
                let
                    refusedMidPress : List Page.Msg
                    refusedMidPress =
                        [ Page.ThreadsMsg (Threads.LaterPressed "c1"), Page.PressMsg Press.PressStarted, TestPage.replyRefused "page-1:1" "thread c1 was withdrawn" ]
                in
                Expect.all
                    [ \_ -> cardIn "c1" (modelAfter refusedMidPress) |> Query.hasNot [ attribute (Html.Attributes.attribute "data-part" "refused") ]
                    , \_ -> cardIn "c1" (modelAfter (refusedMidPress ++ [ Page.PressMsg Press.PressEnded ])) |> Query.has [ attribute (Html.Attributes.attribute "data-part" "refused") ]
                    ]
                    ()
        , test "a refusal already shown stays through a press" <|
            \_ ->
                modelAfter
                    [ Page.ThreadsMsg (Threads.LaterPressed "c1")
                    , TestPage.replyRefused "page-1:1" "thread c1 was withdrawn"
                    , Page.ThreadsMsg (Threads.LaterPressed "c2")
                    , Page.PressMsg Press.PressStarted
                    ]
                    |> Expect.all
                        [ TestPage.pressesHeard >> .release >> Expect.equal True
                        , cardIn "c1" >> Query.has [ attribute (Html.Attributes.attribute "data-part" "refused") ]
                        ]
        , test "a card being sent keeps its options disabled through a press" <|
            \_ ->
                modelAfter [ Page.ThreadsMsg (Threads.AnswerPressed "c1" "8080"), Page.ThreadsMsg (Threads.SendPressed "orm-post"), Page.PressMsg Press.PressStarted ]
                    |> Expect.all
                        [ TestPage.pressesHeard >> .release >> Expect.equal True
                        , cardIn "c1"
                            >> Query.find [ class "options" ]
                            >> Query.findAll [ tag "button" ]
                            >> Expect.all
                                [ Query.count (Expect.equal 2)
                                , Query.each (Query.has [ attribute (Html.Attributes.disabled True) ])
                                ]
                        ]
        , test "both ends of a press are listed in a report" <|
            \_ ->
                modelAfter [ Page.PressMsg Press.PressStarted, Page.PressMsg Press.PressEnded ]
                    |> Page.messages
                    |> List.reverse
                    |> List.take 2
                    |> Expect.equal [ "PressEnded", "PressStarted" ]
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
                                [ Query.has [ dataState row.state ]
                                , row.drawn
                                ]
            )
            [ { name = "stays open when answered by an option click, as the focus moves on"
              , msgs = answering
              , state = "answered, picked"
              , drawn = showsItsOptions
              }
            , { name = "stays open when answered by an option key, as the focus moves on"
              , msgs = [ Page.ThreadsMsg (Threads.CardFocused "c5"), Page.ThreadsMsg (Threads.OptionKeyed "c5" "8080") ]
              , state = "answered, picked"
              , drawn = showsItsOptions
              }
            , { name = "stays open when answered with typed text by the Use button"
              , msgs = [ Page.ThreadsMsg (Threads.CardFocused "c5"), Page.ThreadsMsg (Threads.TypedChanged "c5" "maybe"), Page.ThreadsMsg (Threads.TypedUsed "c5") ]
              , state = "answered, typed"
              , drawn = showsItsOptions
              }
            , { name = "stays open when answered with typed text by Enter"
              , msgs = [ Page.ThreadsMsg (Threads.CardFocused "c5"), Page.ThreadsMsg (Threads.TypedChanged "c5" "maybe"), Page.ThreadsMsg (Threads.TypedKeyed "c5") ]
              , state = "answered, typed"
              , drawn = showsItsOptions
              }
            , { name = "is folded when the Use button sends nothing for blank text"
              , msgs = [ Page.ThreadsMsg (Threads.CardFocused "c5"), Page.ThreadsMsg (Threads.TypedChanged "c5" "  "), Page.ThreadsMsg (Threads.TypedUsed "c5"), Page.ThreadsMsg (Threads.CardFocused "c3") ]
              , state = "parked"
              , drawn = isFolded
              }
            , { name = "is folded when Enter sends nothing for blank text"
              , msgs = [ Page.ThreadsMsg (Threads.CardFocused "c5"), Page.ThreadsMsg (Threads.TypedChanged "c5" "  "), Page.ThreadsMsg (Threads.TypedKeyed "c5"), Page.ThreadsMsg (Threads.CardFocused "c3") ]
              , state = "parked"
              , drawn = isFolded
              }
            , { name = "is folded again when docket refuses the answer"
              , msgs = answering ++ [ TestPage.replyRefused "page-1:1" "thread c5 was sent" ]
              , state = "parked"
              , drawn = isFolded
              }
            , { name = "is folded at once when parked again before the answer lands"
              , msgs = [ Page.ThreadsMsg (Threads.CardFocused "c5"), Page.ThreadsMsg (Threads.AnswerPressed "c5" "8080"), Page.ThreadsMsg (Threads.LaterPressed "c5"), Page.ThreadsMsg (Threads.CardFocused "c3") ]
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
                            |> TestPage.pressesHeard
                            |> Expect.equal { start = row.start, release = row.release }
            )
            [ { name = "nothing on a fresh board", msgs = [], start = False, release = False }
            , { name = "nothing while an open card is focused", msgs = [ Page.ThreadsMsg (Threads.CardFocused "c3") ], start = False, release = False }
            , { name = "nothing for a parked card that is folded", msgs = [ Page.ThreadsMsg (Threads.CardFocused "c5"), Page.ThreadsMsg (Threads.CardFocused "c3") ], start = False, release = False }
            , { name = "a press while a parked card is focused", msgs = [ Page.ThreadsMsg (Threads.CardFocused "c5") ], start = True, release = False }
            , { name = "a press while a park is on its way, as its line goes when it lands", msgs = [ Page.ThreadsMsg (Threads.LaterPressed "c1") ], start = True, release = False }
            , { name = "no press once that park has landed and the focus has moved on", msgs = [ Page.ThreadsMsg (Threads.LaterPressed "c1"), parkLanded 1, changed [ parked "c1" ] ], start = False, release = False }
            , { name = "a press while a parked card's answer is on its way", msgs = answering, start = True, release = False }
            , { name = "no press once that answer has landed", msgs = answering ++ [ parkLanded 1, changed [ answered "c5" ] ], start = False, release = False }
            , { name = "the release while a card is held", msgs = pressedAway, start = False, release = True }
            , { name = "no release once the press has ended", msgs = pressedAway ++ [ Page.PressMsg Press.PressEnded ], start = False, release = False }
            , { name = "no release after a press that held nothing", msgs = [ Page.ThreadsMsg (Threads.CardFocused "c3"), Page.PressMsg Press.PressStarted ], start = False, release = False }
            ]
        )


events : Test
events =
    describe "which mouse events count"
        [ test "a press of the primary button starts a hold" <|
            \_ ->
                Decode.decodeValue Press.pressDecoder (mouse "button" 0)
                    |> Expect.equal (Ok Press.PressStarted)
        , test "a press of the middle button holds nothing" <|
            \_ ->
                Decode.decodeValue Press.pressDecoder (mouse "button" 1)
                    |> Expect.err
        , test "a press of the right button holds nothing" <|
            \_ ->
                Decode.decodeValue Press.pressDecoder (mouse "button" 2)
                    |> Expect.err
        , test "a move with no button down ends a hold" <|
            \_ ->
                Decode.decodeValue Press.strayMoveDecoder (mouse "buttons" 0)
                    |> Expect.equal (Ok Press.PressEnded)
        , test "a move with the primary button down ends nothing" <|
            \_ ->
                Decode.decodeValue Press.strayMoveDecoder (mouse "buttons" 1)
                    |> Expect.err
        ]


savedPages : Test
savedPages =
    describe "a saved page"
        [ test "brings back how the press found the cards, a typed answer included" <|
            \_ ->
                let
                    model : Page.Model
                    model =
                        modelAfter
                            [ Page.ThreadsMsg (Threads.TypedChanged "c2" "maybe")
                            , Page.ThreadsMsg (Threads.TypedUsed "c2")
                            , Page.ThreadsMsg (Threads.LaterPressed "c1")
                            , Page.ThreadsMsg (Threads.CardFocused "c5")
                            , Page.PressMsg Press.PressStarted
                            ]
                in
                model
                    |> Page.encodeModel
                    |> Decode.decodeValue Page.modelDecoder
                    |> Result.map (\m -> ( m.pressed /= Nothing, m.pressed == model.pressed ))
                    |> Expect.equal (Ok ( True, True ))
        , test "has no pressed key outside a press" <|
            \_ ->
                modelAfter []
                    |> Page.encodeModel
                    |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                    |> Result.map (List.map Tuple.first >> List.filter (\key -> key == "pressed"))
                    |> Expect.equal (Ok [])
        , test "saved before presses were recorded reads none" <|
            \_ ->
                modelAfter [ Page.ThreadsMsg (Threads.CardFocused "c5"), Page.PressMsg Press.PressStarted ]
                    |> Page.encodeModel
                    |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                    |> Result.map (List.filter (\( key, _ ) -> key /= "pressed") >> Encode.object)
                    |> Result.andThen (Decode.decodeValue Page.modelDecoder)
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
                                ((TestPage.pressesHeard >> .release >> Expect.equal row.release)
                                    :: List.map (\card -> cardIn card >> isInFull) row.full
                                    ++ List.map (\card -> cardIn card >> isFolded) row.folded
                                )
            )
            [ { name = "a key that moves the focus to a folded parked card shows it in full"
              , msgs = [ Page.ThreadsMsg (Threads.CardMoved "c6") ]
              , release = False
              , full = [ "c6" ]
              , folded = [ "c5" ]
              }
            , { name = "typing by key in the parked card moved to has its field on the page"
              , msgs = [ Page.ThreadsMsg (Threads.CardMoved "c6"), Page.ThreadsMsg (Threads.TypeKeyed "c6") ]
              , release = False
              , full = [ "c6" ]
              , folded = [ "c5" ]
              }
            , { name = "the key that starts typing"
              , msgs = [ Page.ThreadsMsg (Threads.TypeKeyed "c3") ]
              , release = False
              , full = []
              , folded = [ "c5", "c6" ]
              }
            , { name = "an option key"
              , msgs = [ Page.ThreadsMsg (Threads.OptionKeyed "c1" "8080") ]
              , release = False
              , full = []
              , folded = [ "c5", "c6" ]
              }
            , { name = "the park key"
              , msgs = [ Page.ThreadsMsg (Threads.ParkKeyed "c1") ]
              , release = False
              , full = []
              , folded = [ "c5", "c6" ]
              }
            , { name = "Enter in an answer field"
              , msgs = [ Page.ThreadsMsg (Threads.TypedKeyed "c3") ]
              , release = False
              , full = []
              , folded = [ "c5", "c6" ]
              }
            , { name = "the undo key"
              , msgs = [ Page.ThreadsMsg Threads.UndoKeyed ]
              , release = False
              , full = []
              , folded = [ "c5", "c6" ]
              }
            , { name = "not an option clicked"
              , msgs = [ Page.ThreadsMsg (Threads.AnswerPressed "c1" "8080") ]
              , release = True
              , full = [ "c5" ]
              , folded = [ "c6" ]
              }
            , { name = "not the park button"
              , msgs = [ Page.ThreadsMsg (Threads.LaterPressed "c1") ]
              , release = True
              , full = [ "c5" ]
              , folded = [ "c6" ]
              }
            , { name = "not the Use button"
              , msgs = [ Page.ThreadsMsg (Threads.TypedChanged "c1" "maybe"), Page.ThreadsMsg (Threads.TypedUsed "c1") ]
              , release = True
              , full = [ "c5" ]
              , folded = [ "c6" ]
              }
            , { name = "not a click into an answer field"
              , msgs = [ Page.ThreadsMsg (Threads.FieldFocused "c2") ]
              , release = True
              , full = [ "c5" ]
              , folded = [ "c6" ]
              }
            ]
        )


{-| c5 is focused when the mouse goes down, and the press focuses c3.
-}
pressedAway : List Page.Msg
pressedAway =
    [ Page.ThreadsMsg (Threads.CardFocused "c5"), Page.PressMsg Press.PressStarted, Page.ThreadsMsg (Threads.CardFocused "c3") ]


{-| c1 is parked, and the park lands while the mouse is down.
-}
parkLandsMidPress : List Page.Msg
parkLandsMidPress =
    [ Page.ThreadsMsg (Threads.LaterPressed "c1"), Page.PressMsg Press.PressStarted, parkLanded 1, changed [ parked "c1" ] ]


{-| The reply that takes the page's change of that number.
-}
parkLanded : Int -> Page.Msg
parkLanded number =
    TestPage.replyLanded ("page-1:" ++ String.fromInt number) 2


{-| The focused c5 is answered with an option, and the focus is then on the open
c3; no reply has arrived.
-}
answering : List Page.Msg
answering =
    [ Page.ThreadsMsg (Threads.CardFocused "c5"), Page.ThreadsMsg (Threads.AnswerPressed "c5" "8080"), Page.ThreadsMsg (Threads.CardFocused "c3") ]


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


open : String -> Snapshot.Card
open cardId =
    let
        card : Snapshot.Card
        card =
            Fixtures.card
    in
    { card | id = cardId }


parked : String -> Snapshot.Card
parked cardId =
    let
        card : Snapshot.Card
        card =
            open cardId
    in
    { card | status = Later }


answered : String -> Snapshot.Card
answered cardId =
    let
        card : Snapshot.Card
        card =
            open cardId
    in
    { card | status = Answered, answer = "8080" }


session : List Snapshot.Card -> Snapshot.Session
session cards =
    { emptySession | session = "orm-post", project = "/home/ba/workspace/blog", cards = cards }


loaded : Int -> List Snapshot.Card -> Page.Msg
loaded seq cards =
    TestPage.boardLoaded { emptyBoard | seq = seq, home = "/home/ba", sessions = [ session cards ] }


changed : List Snapshot.Card -> Page.Msg
changed cards =
    TestPage.boardChanged { emptyBoard | seq = 2, home = "/home/ba", sessions = [ session cards ] }


{-| The open c1, c2 and c3, and the parked c5 and c6, after the messages.
-}
modelAfter : List Page.Msg -> Page.Model
modelAfter msgs =
    apply (loaded 1 [ open "c1", open "c2", open "c3", parked "c5", parked "c6" ] :: msgs) TestPage.fresh


cardIn : String -> Page.Model -> Query.Single Page.Msg
cardIn card model =
    viewing model
        |> Query.find [ id ("card-" ++ card) ]
