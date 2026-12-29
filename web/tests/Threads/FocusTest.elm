module Threads.FocusTest exposing (suite)

import Expect
import Fixtures exposing (card, emptyBoard)
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Page.Page as Page
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, id, tag, text)
import TestPage exposing (apply, update, viewing)
import TestQuery exposing (dataPart, dataPiece, dataPlace, dataState)
import Threads.CardView as CardView
import Threads.Threads as Threads
import Threads.ThreadsFixtures exposing (appliedTo, cardNamed, focusOf, session, sessionIn, shownThen, startBoardOf, threeCards, typingOf, withBoard)


suite : Test
suite =
    describe "Focus"
        [ describe "focus"
            [ test "CardFocused sets focused and leaves typing empty" <|
                \_ ->
                    appliedTo [ Page.ThreadsMsg (Threads.CardFocused "c2") ]
                        |> Expect.all [ focusOf >> Expect.equal (Just "c2"), typingOf >> Expect.equal Nothing ]
            , test "FieldFocused sets focused and typing to the card" <|
                \_ ->
                    appliedTo [ Page.ThreadsMsg (Threads.FieldFocused "c1") ]
                        |> Expect.all [ focusOf >> Expect.equal (Just "c1"), typingOf >> Expect.equal (Just "c1") ]
            , test "CardFocused on another card ends typing and moves focus" <|
                \_ ->
                    appliedTo [ Page.ThreadsMsg (Threads.FieldFocused "c1"), Page.ThreadsMsg (Threads.CardFocused "c2") ]
                        |> Expect.all [ focusOf >> Expect.equal (Just "c2"), typingOf >> Expect.equal Nothing ]
            , test "CardFocused on the card being typed in keeps typing" <|
                \_ ->
                    appliedTo [ Page.ThreadsMsg (Threads.FieldFocused "c1"), Page.ThreadsMsg (Threads.CardFocused "c1") ]
                        |> Expect.all [ focusOf >> Expect.equal (Just "c1"), typingOf >> Expect.equal (Just "c1") ]
            , test "FieldBlurred ends typing and keeps focus" <|
                \_ ->
                    appliedTo [ Page.ThreadsMsg (Threads.FieldFocused "c1"), Page.ThreadsMsg (Threads.FieldBlurred "c1") ]
                        |> Expect.all [ focusOf >> Expect.equal (Just "c1"), typingOf >> Expect.equal Nothing ]
            , test "FieldBlurred of a card that is not being typed in changes nothing" <|
                \_ ->
                    appliedTo [ Page.ThreadsMsg (Threads.FieldFocused "c1"), Page.ThreadsMsg (Threads.FieldBlurred "c2") ]
                        |> Expect.all [ focusOf >> Expect.equal (Just "c1"), typingOf >> Expect.equal (Just "c1") ]
            , test "the mouse going down on a button of a card changes nothing in the model and is not kept in the history" <|
                \_ ->
                    let
                        before : Page.Model
                        before =
                            appliedTo [ Page.ThreadsMsg (Threads.FieldFocused "c1") ]

                        after : Page.Model
                        after =
                            update (Page.ThreadsMsg Threads.ButtonDown) before
                    in
                    ( Page.encodeModel after, Page.messages after )
                        |> Expect.equal ( Page.encodeModel before, Page.messages before )
            , describe "a click on a card's button ends typing"
                (List.map
                    (\{ name, msgs, want } ->
                        test name <|
                            \_ ->
                                startBoard [ { card | id = "c1" }, { card | id = "c2" }, { card | id = "c3" } ]
                                    |> apply msgs
                                    |> Expect.all [ focusOf >> Expect.equal (Just want), typingOf >> Expect.equal Nothing ]
                    )
                    [ { name = "an option of the last card, which stays the one you are on", msgs = [ Page.ThreadsMsg (Threads.FieldFocused "c3"), Page.ThreadsMsg (Threads.AnswerPressed "c3" "8080") ], want = "c3" }
                    , { name = "park of the last card, which stays the one you are on", msgs = [ Page.ThreadsMsg (Threads.FieldFocused "c3"), Page.ThreadsMsg (Threads.LaterPressed "c3") ], want = "c3" }
                    , { name = "Use of a card with nothing typed, while typing in another", msgs = [ Page.ThreadsMsg (Threads.FieldFocused "c1"), Page.ThreadsMsg (Threads.TypedUsed "c2") ], want = "c2" }
                    ]
                )
            , test "a fresh page is focused nowhere and typing nowhere" <|
                \_ ->
                    appliedTo []
                        |> Expect.all [ focusOf >> Expect.equal Nothing, typingOf >> Expect.equal Nothing ]
            , test "the focus messages make no request" <|
                \_ ->
                    [ Page.ThreadsMsg (Threads.CardFocused "c1"), Page.ThreadsMsg (Threads.FieldFocused "c1"), Page.ThreadsMsg (Threads.FieldBlurred "c1") ]
                        |> List.map (Main.requestsFor withBoard)
                        |> Expect.equal [ [], [], [] ]
            , describe "placeOf"
                (List.map
                    (\{ name, msgs, cardId, want } ->
                        test name <|
                            \_ ->
                                TestPage.placeOf (appliedTo msgs) (cardNamed cardId)
                                    |> Expect.equal want
                    )
                    [ { name = "the focused card is focused", msgs = [ Page.ThreadsMsg (Threads.CardFocused "c1") ], cardId = "c1", want = CardView.Focused }
                    , { name = "another card stays without a place, even with an unsent draft", msgs = [ Page.ThreadsMsg (Threads.TypedChanged "c2" "retry"), Page.ThreadsMsg (Threads.CardFocused "c1") ], cardId = "c2", want = CardView.NoPlace }
                    , { name = "the card being typed in is typing, with its typed text", msgs = [ Page.ThreadsMsg (Threads.TypedChanged "c1" "retry"), Page.ThreadsMsg (Threads.FieldFocused "c1") ], cardId = "c1", want = CardView.Typing "retry" }
                    , { name = "a typing card with no typed text types the empty text", msgs = [ Page.ThreadsMsg (Threads.TypedChanged "c1" "retry"), Page.ThreadsMsg (Threads.FieldFocused "c2") ], cardId = "c2", want = CardView.Typing "" }
                    , { name = "a card left after typing is focused", msgs = [ Page.ThreadsMsg (Threads.FieldFocused "c1"), Page.ThreadsMsg (Threads.FieldBlurred "c1") ], cardId = "c1", want = CardView.Focused }
                    ]
                )
            , describe "start here"
                [ test "the first open card is where to start" <|
                    \_ ->
                        startBoard [ { card | id = "c1", status = Answered, answer = "8080" }, { card | id = "c2" }, { card | id = "c3" } ]
                            |> placesOf [ "c1", "c2", "c3" ]
                            |> Expect.equal [ CardView.NoPlace, CardView.StartHere, CardView.NoPlace ]
                , test "no card is where to start once a card is focused" <|
                    \_ ->
                        startBoard [ { card | id = "c1", status = Answered, answer = "8080" }, { card | id = "c2" }, { card | id = "c3" } ]
                            |> update (Page.ThreadsMsg (Threads.CardFocused "c3"))
                            |> placesOf [ "c1", "c2", "c3" ]
                            |> Expect.equal [ CardView.NoPlace, CardView.NoPlace, CardView.Focused ]
                , test "no card is where to start once a field is focused" <|
                    \_ ->
                        startBoard [ { card | id = "c1" }, { card | id = "c2" } ]
                            |> update (Page.ThreadsMsg (Threads.FieldFocused "c2"))
                            |> placesOf [ "c1", "c2" ]
                            |> Expect.equal [ CardView.NoPlace, CardView.Typing "" ]
                , test "with nothing open no card is where to start" <|
                    \_ ->
                        startBoard [ { card | id = "c1", status = Answered, answer = "8080" }, { card | id = "c2", status = Later } ]
                            |> placesOf [ "c1", "c2" ]
                            |> Expect.equal [ CardView.NoPlace, CardView.NoPlace ]
                , test "a sent card is not where to start" <|
                    \_ ->
                        startBoard [ { card | id = "c1", status = Sent, answer = "8080" }, { card | id = "c2" } ]
                            |> placesOf [ "c1", "c2" ]
                            |> Expect.equal [ CardView.NoPlace, CardView.StartHere ]
                , test "a sent card does not set the source order the page draws" <|
                    \_ ->
                        startBoard
                            [ { card | id = "c1", source = "b", status = Sent, answer = "8080" }
                            , { card | id = "c2", source = "a" }
                            , { card | id = "c3", source = "b" }
                            ]
                            |> placesOf [ "c1", "c2", "c3" ]
                            |> Expect.equal [ CardView.NoPlace, CardView.StartHere, CardView.NoPlace ]
                , test "a first stack with nothing open leaves the start to the next stack's first open card" <|
                    \_ ->
                        startBoardOf
                            [ sessionIn "s1" "/work/shop" [ { card | id = "c1", status = Answered, answer = "8080" }, { card | id = "c2", status = Later } ]
                            , sessionIn "s2" "/work/shop" [ { card | id = "c5", source = "story-2", question = "Keep the logs?" } ]
                            ]
                            |> placesOf [ "c1", "c2", "c5" ]
                            |> Expect.equal [ CardView.NoPlace, CardView.NoPlace, CardView.StartHere ]
                , test "projects are taken by first appearance, not by name" <|
                    \_ ->
                        startBoardOf
                            [ sessionIn "s1" "/work/zed" [ { card | id = "c1" } ]
                            , sessionIn "s2" "/work/alpha" [ { card | id = "c2" } ]
                            ]
                            |> placesOf [ "c1", "c2" ]
                            |> Expect.equal [ CardView.StartHere, CardView.NoPlace ]
                , test "a session's later source group follows the earlier one" <|
                    \_ ->
                        startBoard
                            [ { card | id = "c1", source = "a", status = Answered, answer = "8080" }
                            , { card | id = "c2", source = "b" }
                            , { card | id = "c3", source = "a" }
                            ]
                            |> placesOf [ "c1", "c2", "c3" ]
                            |> Expect.equal [ CardView.NoPlace, CardView.NoPlace, CardView.StartHere ]
                , test "a lane that comes ahead in the board but after the shown lane does not take the start" <|
                    \_ ->
                        shownThen
                            [ sessionIn "s1" "/work/shop" [ { card | id = "c3" } ] ]
                            [ sessionIn "s2" "/work/till" [ { card | id = "c1" } ], sessionIn "s1" "/work/shop" [ { card | id = "c3" } ] ]
                            |> placesOf [ "c1", "c3" ]
                            |> Expect.equal [ CardView.NoPlace, CardView.StartHere ]
                , test "a source group that comes ahead in the board but after the shown group does not take the start" <|
                    \_ ->
                        shownThen
                            [ sessionIn "s1" "/work/shop" [ { card | id = "c3", source = "b" } ] ]
                            [ sessionIn "s1" "/work/shop" [ { card | id = "c1", source = "a" }, { card | id = "c3", source = "b" } ] ]
                            |> placesOf [ "c1", "c3" ]
                            |> Expect.equal [ CardView.NoPlace, CardView.StartHere ]
                , test "exactly one card on the page shows the Start here tag" <|
                    \_ ->
                        focusView [] threeCards
                            |> Query.findAll [ dataPart "tag", exactText "Start here" ]
                            |> Query.count (Expect.equal 1)
                , test "no card shows the Start here tag once a card is focused" <|
                    \_ ->
                        focusView [ Page.ThreadsMsg (Threads.CardFocused "c2") ] threeCards
                            |> Query.findAll [ dataPart "tag", exactText "Start here" ]
                            |> Query.count (Expect.equal 0)
                ]
            , test "an answered card keeps its answer state and gets the place" <|
                \_ ->
                    focusView [ Page.ThreadsMsg (Threads.CardFocused "c1") ] [ { card | status = Answered, answer = "9090" } ]
                        |> Query.find [ id "card-c1" ]
                        |> Expect.all
                            [ Query.has [ attribute (Html.Attributes.attribute "data-state" "answered, picked") ]
                            , Query.has [ attribute (Html.Attributes.attribute "data-place" "focused") ]
                            ]
            , test "a parked card keeps its answer state and gets the place" <|
                \_ ->
                    focusView [ Page.ThreadsMsg (Threads.CardFocused "c1") ] [ { card | status = Later } ]
                        |> Query.find [ id "card-c1" ]
                        |> Expect.all
                            [ Query.has [ attribute (Html.Attributes.attribute "data-state" "parked") ]
                            , Query.has [ attribute (Html.Attributes.attribute "data-place" "focused") ]
                            ]
            , test "the focused card is data-place focused and the others none" <|
                \_ ->
                    focusView [ Page.ThreadsMsg (Threads.CardFocused "c2") ] threeCards
                        |> Expect.all
                            [ placeOn "c1" "none"
                            , placeOn "c2" "focused"
                            , placeOn "c3" "none"
                            ]
            , test "the card being typed in is data-place typing and shows the tag Typing" <|
                \_ ->
                    focusView [ Page.ThreadsMsg (Threads.FieldFocused "c1") ] threeCards
                        |> Expect.all
                            [ placeOn "c1" "typing"
                            , Query.find [ id "card-c1" ] >> Query.has [ dataPart "tag", text "Typing" ]
                            , Query.find [ id "card-c2" ] >> Query.hasNot [ dataPart "tag" ]
                            ]
            , test "the stack of the focused card is active and shows the label active" <|
                \_ ->
                    focusView [ Page.ThreadsMsg (Threads.CardFocused "c2") ] threeCards
                        |> Expect.all
                            [ stackOfSession "s1" >> Query.has [ dataState "active", dataPart "active-label", text "active" ]
                            , stackOfSession "s3" >> Query.has [ dataState "inactive" ]
                            , stackOfSession "s3" >> Query.hasNot [ dataPart "active-label" ]
                            ]
            , test "no stack is active before a card is focused" <|
                \_ ->
                    focusView [] threeCards
                        |> Expect.all
                            [ stackOfSession "s1" >> Query.has [ dataState "inactive" ]
                            , stackOfSession "s3" >> Query.has [ dataState "inactive" ]
                            , Query.hasNot [ dataPart "active-label" ]
                            ]
            , test "a card that was sent no longer makes its session's stack active" <|
                \_ ->
                    focusView [ Page.ThreadsMsg (Threads.CardFocused "c1") ]
                        [ { card | id = "c1", status = Sent, answer = "8080" }
                        , { card | id = "c2" }
                        , { card | id = "c3" }
                        ]
                        |> Expect.all
                            [ stackOfSession "s1" >> Query.has [ dataState "inactive" ]
                            , Query.hasNot [ dataPart "active-label" ]
                            ]
            , test "focusin on a card sends CardFocused with its id" <|
                \_ ->
                    focusView [] threeCards
                        |> Query.find [ id "card-c2" ]
                        |> Event.simulate (Event.custom "focusin" (Encode.object []))
                        |> Event.expect (Page.ThreadsMsg (Threads.CardFocused "c2"))
            , test "a click on a card's typed answer sends TypedAnswerPressed with its id" <|
                \_ ->
                    focusView [] [ { card | status = Answered, answer = "Ledger" } ]
                        |> Query.find [ id "card-c1" ]
                        |> Query.find [ class "typed-answer" ]
                        |> Event.simulate Event.click
                        |> Event.expect (Page.ThreadsMsg (Threads.TypedAnswerPressed "c1"))
            , test "focus on a card's field sends FieldFocused with its id" <|
                \_ ->
                    focusView [] threeCards
                        |> Query.find [ id "card-c3" ]
                        |> Query.find [ tag "textarea" ]
                        |> Event.simulate (Event.custom "focus" (Encode.object []))
                        |> Event.expect (Page.ThreadsMsg (Threads.FieldFocused "c3"))
            , test "blur on a card's field sends FieldBlurred with its id" <|
                \_ ->
                    focusView [] threeCards
                        |> Query.find [ id "card-c3" ]
                        |> Query.find [ tag "textarea" ]
                        |> Event.simulate (Event.custom "blur" (Encode.object []))
                        |> Event.expect (Page.ThreadsMsg (Threads.FieldBlurred "c3"))
            ]
        , describe "scroll rules no browser test runs"
            [ test "a board that arrives with no scroll pending leaves none pending, and after an answer's own board the next board finds none pending" <|
                \_ ->
                    let
                        nextBoard : Int -> Page.Msg
                        nextBoard seq =
                            TestPage.boardLoaded { emptyBoard | seq = seq, sessions = [ session [ { card | status = Answered, answer = "8080" }, { card | id = "c2" } ] ] }

                        moved : Page.Model
                        moved =
                            appliedTo [ Page.ThreadsMsg (Threads.CardMoved "c1") ]

                        unasked : Page.Model
                        unasked =
                            update (nextBoard 2) moved

                        answered : Page.Model
                        answered =
                            appliedTo [ Page.ThreadsMsg (Threads.CardFocused "c1"), Page.ThreadsMsg (Threads.OptionKeyed "c1" "8080") ]

                        answersOwn : Page.Model
                        answersOwn =
                            update (nextBoard 2) answered

                        later : Page.Model
                        later =
                            update (nextBoard 3) answersOwn
                    in
                    List.map scrollPendingOf [ moved, unasked, answered, answersOwn, later ]
                        |> Expect.equal [ Ok False, Ok False, Ok True, Ok False, Ok False ]
            ]
        ]


{-| The page, showing these cards, with the given messages applied; a card
whose id is c3 is in s3, the others in s1.
-}
focusView : List Page.Msg -> List Snapshot.Card -> Query.Single Page.Msg
focusView msgs cards =
    let
        ( inS3, inS1 ) =
            List.partition (\c -> c.id == "c3") cards

        board : Snapshot.Snapshot
        board =
            { emptyBoard
                | sessions =
                    [ sessionIn "s1" "/work/shop" inS1
                    , sessionIn "s3" "/work/blog" inS3
                    ]
            }
    in
    apply (TestPage.boardLoaded board :: msgs) TestPage.fresh
        |> viewing


placeOn : String -> String -> Query.Single Page.Msg -> Expect.Expectation
placeOn cardId place view =
    view
        |> Query.find [ id ("card-" ++ cardId) ]
        |> Query.has [ dataPlace place ]


stackOfSession : String -> Query.Single Page.Msg -> Query.Single Page.Msg
stackOfSession name view =
    view
        |> Query.findAll [ dataPiece "stack", containing [ dataPart "session", exactText name ] ]
        |> Query.first


startBoard : List Snapshot.Card -> Page.Model
startBoard cards =
    startBoardOf [ sessionIn "s1" "/work/shop" cards ]


placesOf : List String -> Page.Model -> List CardView.Place
placesOf ids m =
    m.board.sessions
        |> List.concatMap .cards
        |> List.filter (\c -> List.member c.id ids)
        |> List.map (TestPage.placeOf m)


scrollPendingOf : Page.Model -> Result Decode.Error Bool
scrollPendingOf m =
    Page.encodeModel m
        |> Decode.decodeValue (Decode.field "scrollPending" Decode.bool)
