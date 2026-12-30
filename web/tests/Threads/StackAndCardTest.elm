module Threads.StackAndCardTest exposing (suite)

import Dict
import Expect
import Fixtures exposing (card, emptyBoard, emptyDetail)
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.RichText as RichText
import Main
import Page.Page as Page
import Page.PageKeys as PageKeys
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, id, tag, text)
import TestPage exposing (apply, flags, update, viewing)
import TestQuery exposing (Child(..), childrenAre, dataPart, dataPiece, dataState, openAttribute)
import Threads.Threads as Threads
import Threads.ThreadsFixtures exposing (answeredC1, appliedTo, boardAt, cardNamed, changed, decodedFrom, keycapOf, loaded, planning, runningLoaded, sentC1, session, sessionIn, shownThen, startBoardOf, threeCards, viewAfter, viewingSessions, withBoard)


suite : Test
suite =
    describe "StackAndCard"
        [ test "a card shows its question, recommendation and why" <|
            \_ ->
                viewingSessions [ session [ card ] ]
                    |> Expect.all
                        [ Query.has [ text "Which port?" ]
                        , Query.has [ text "Use 8080" ]
                        , Query.has [ text "It is free on every machine." ]
                        ]
        , test "the first option is labelled suggested and the others by their text" <|
            \_ ->
                viewingSessions [ session [ card ] ]
                    |> Expect.all
                        [ Query.has [ tag "button", text "8080 (suggested)" ]
                        , Query.has [ tag "button", text "9090" ]
                        ]
        , test "a source shows its briefing" <|
            \_ ->
                viewingSessions [ session [ card ] ]
                    |> Query.find [ dataPart "briefing" ]
                    |> Query.has [ text "story-1", text "the server story; the docs carry on" ]
        , test "a briefing's line break ends its first line, and the rest is folded under it" <|
            \_ ->
                viewingSessions [ session [ { card | briefingDoc = RichText.fromText "Where it stands.\nWhat waits on it." } ] ]
                    |> Query.find [ dataPart "briefing" ]
                    |> Expect.all
                        [ Query.find [ dataPart "first-line" ] >> Query.has [ text "Where it stands." ]
                        , Query.find [ dataPart "rest" ] >> Query.has [ text "What waits on it." ]
                        , Query.findAll [ tag "br" ] >> Query.count (Expect.equal 0)
                        ]
        , test "a detail is a details element with its title as summary, closed at first" <|
            \_ ->
                viewingSessions [ session [ { card | details = [ { emptyDetail | title = "Today", body = "We log everything at info.", bodyDoc = RichText.fromText "We log everything at info." } ] } ] ]
                    |> Query.find [ tag "details" ]
                    |> Expect.all
                        [ Query.has [ tag "summary", text "Today" ]
                        , Query.has [ text "We log everything at info." ]
                        , Query.hasNot [ openAttribute ]
                        ]
        , test "sources are listed in the order their first ask arrived, with their cards" <|
            \_ ->
                let
                    cards : List Snapshot.Card
                    cards =
                        [ { card | id = "c1", source = "story-2" }
                        , { card | id = "c2", source = "story-1" }
                        , { card | id = "c3", source = "story-2" }
                        ]
                in
                viewingSessions [ session cards ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "source" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPart "source" ] >> Query.index 0 >> Query.has [ text "story-2" ]
                        , Query.findAll [ dataPart "source" ] >> Query.index 1 >> Query.has [ text "story-1" ]
                        , Query.findAll [ dataPiece "card" ] >> Query.count (Expect.equal 3)
                        , Query.findAll [ dataPiece "card" ] >> Query.index 0 >> Query.has [ id "card-c1" ]
                        , Query.findAll [ dataPiece "card" ] >> Query.index 1 >> Query.has [ id "card-c3" ]
                        , Query.findAll [ dataPiece "card" ] >> Query.index 2 >> Query.has [ id "card-c2" ]
                        ]
        , test "each source group holds its own cards and not another source's" <|
            \_ ->
                let
                    cards : List Snapshot.Card
                    cards =
                        [ { card | id = "c1", source = "story-2" }
                        , { card | id = "c2", source = "story-1" }
                        , { card | id = "c3", source = "story-2" }
                        ]
                in
                viewingSessions [ session cards ]
                    |> Query.findAll [ dataPart "source" ]
                    |> Expect.all
                        [ Query.index 0
                            >> Expect.all
                                [ Query.has [ text "story-2" ]
                                , Query.has [ id "card-c1" ]
                                , Query.has [ id "card-c3" ]
                                , Query.hasNot [ id "card-c2" ]
                                ]
                        , Query.index 1
                            >> Expect.all
                                [ Query.has [ text "story-1" ]
                                , Query.has [ id "card-c2" ]
                                , Query.hasNot [ id "card-c1" ]
                                , Query.hasNot [ id "card-c3" ]
                                ]
                        ]
        , test "a sent card is not shown" <|
            \_ ->
                viewingSessions [ session [ { card | status = Sent, answer = "9090" }, { card | id = "c2" } ] ]
                    |> Expect.all
                        [ Query.hasNot [ id "card-c1" ]
                        , Query.has [ id "card-c2" ]
                        ]
        , test "a withdrawn card is not shown" <|
            \_ ->
                viewingSessions [ session [ { card | status = Withdrawn }, { card | id = "c2" } ] ]
                    |> Expect.all
                        [ Query.hasNot [ id "card-c1" ]
                        , Query.has [ id "card-c2" ]
                        ]
        , test "a project whose sessions hold only withdrawn cards is not listed" <|
            \_ ->
                viewingSessions
                    [ sessionIn "s1" "/work/shop" [ { card | id = "c1", status = Withdrawn } ]
                    , sessionIn "s2" "/work/blog" [ { card | id = "c2" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 1)
                        , Query.hasNot [ text "/work/shop" ]
                        , Query.has [ text "/work/blog" ]
                        ]
        , test "a withdrawn card leaves a stack's count" <|
            \_ ->
                viewingSessions [ session [ { card | status = Withdrawn }, { card | id = "c2" }, { card | id = "c3" } ] ]
                    |> Query.find [ dataPart "count" ]
                    |> TestQuery.countReads "0/2"
        , test "a board that brings the focused card withdrawn clears focus, typing and its typed text" <|
            \_ ->
                typingInC1
                    |> loaded [ session [ { card | status = Withdrawn }, { card | id = "c2" } ] ]
                    |> Expect.all
                        [ .threads >> .focused >> Expect.equal Nothing
                        , .threads >> .typing >> Expect.equal Nothing
                        , .threads >> .typed >> Dict.get "c1" >> Expect.equal Nothing
                        ]
        , test "a board that withdraws another card leaves focus, typing and typed text" <|
            \_ ->
                typingInC1
                    |> loaded [ session [ card, { card | id = "c2", status = Withdrawn } ] ]
                    |> Expect.all
                        [ TestPage.focusedThread >> Expect.equal (Just "c1")
                        , .threads >> .typing >> Expect.equal (Just "c1")
                        , .threads >> .typed >> Dict.get "c1" >> Expect.equal (Just "80")
                        ]
        , test "an answered card shows the Answered label and not the text answered: " <|
            \_ ->
                viewingSessions [ session [ { card | status = Answered, answer = "9090" } ] ]
                    |> Query.find [ id "card-c1" ]
                    |> Expect.all
                        [ Query.has [ class "answered-label", text "Answered" ]
                        , Query.hasNot [ text "answered: " ]
                        ]
        , test "a later card shows the parked tag and not the text later" <|
            \_ ->
                viewingSessions [ session [ { card | status = Later } ] ]
                    |> Query.find [ id "card-c1" ]
                    |> Expect.all
                        [ Query.has [ attribute (Html.Attributes.attribute "data-state" "parked") ]
                        , Query.has [ attribute (Html.Attributes.attribute "data-part" "tag"), exactText "parked" ]
                        , Query.hasNot [ class "status" ]
                        ]
        , test "an open card shows neither the Answered label nor the parked tag" <|
            \_ ->
                viewingSessions [ session [ card ] ]
                    |> Query.find [ id "card-c1" ]
                    |> Expect.all
                        [ Query.hasNot [ class "answered-label" ]
                        , Query.hasNot [ attribute (Html.Attributes.attribute "data-part" "tag"), exactText "parked" ]
                        ]
        , test "a typed answer shows as Typed with the text and a tick" <|
            \_ ->
                viewingSessions [ session [ { card | status = Answered, answer = "no, drop it" } ] ]
                    |> Query.find [ class "typed-answer" ]
                    |> Query.has [ text "Typed", text "no, drop it ✓" ]
        , test "an answer equal to an option shows that option picked" <|
            \_ ->
                viewingSessions [ session [ { card | status = Answered, answer = "9090" } ] ]
                    |> Query.find [ class "option-picked" ]
                    |> Query.has [ exactText "9090 ✓" ]
        , test "each card shows its position among its session's shown cards, in screen order, counted from 1" <|
            \_ ->
                viewingSessions
                    [ session
                        [ { card | id = "c1", source = "story-2" }
                        , { card | id = "c2", source = "story-1", status = Sent, answer = "8080" }
                        , { card | id = "c3", source = "story-1" }
                        , { card | id = "c4", source = "story-2" }
                        ]
                    , sessionIn "s2" "/work/p" [ { card | id = "c5", source = "story-1" } ]
                    ]
                    |> Expect.all
                        [ positionOf "c1" "1"
                        , positionOf "c4" "2"
                        , positionOf "c3" "3"
                        , positionOf "c5" "1"
                        ]
        , test "a card that arrived later and sorts first in the board still counts after the cards kept shown" <|
            \_ ->
                shownThen
                    [ session [ { card | id = "c3", source = "build" } ] ]
                    [ session [ { card | id = "c1", source = "a" }, { card | id = "c3", source = "build" } ] ]
                    |> viewing
                    |> Expect.all
                        [ positionOf "c3" "1"
                        , positionOf "c1" "2"
                        ]
        , test "a model kept in a report comes back with the order it was drawn in, not today's" <|
            \_ ->
                let
                    kept : Page.Model
                    kept =
                        shownThen
                            [ sessionIn "s1" "/work/shop" [ { card | id = "c3" } ] ]
                            [ sessionIn "s2" "/work/till" [ { card | id = "c1" } ], sessionIn "s1" "/work/shop" [ { card | id = "c3" } ] ]
                in
                Decode.decodeValue Page.modelDecoder (Page.encodeModel kept)
                    |> Result.map (\restored -> List.map Tuple.first restored.threads.order)
                    |> Expect.equal (Ok [ "/work/shop", "/work/till" ])
        , test "a page saved without an order decodes with its cards shown" <|
            \_ ->
                startBoardOf [ sessionIn "s3" "/work/shop" [ cardNamed "c1", cardNamed "c3" ] ]
                    |> Page.encodeModel
                    |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                    |> Result.map (List.filter (\( name, _ ) -> name /= "layout") >> Encode.object)
                    |> Result.andThen (Decode.decodeValue Page.modelDecoder)
                    |> Result.withDefault TestPage.fresh
                    |> viewing
                    |> cardsDrawn [ "c1", "c3" ]
        , test "the park button on a card sends LaterPressed" <|
            \_ ->
                viewingSessions [ session [ card ] ]
                    |> Query.find [ tag "button", containing [ text "park" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ThreadsMsg (Threads.LaterPressed "c1"))
        , describe "empty seats"
            [ describe "keep what comes after them where it is"
                (List.map
                    (\row ->
                        test row.name <|
                            \_ ->
                                viewing row.page
                                    |> row.list
                                    |> childrenAre row.want
                    )
                    [ { name = "a lane that left while a card is focused leaves an empty node before the next lane"
                      , page =
                            focusedOnC3 [ sessionIn "s1" "/work/cafe" [ cardNamed "c1" ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                                |> loaded [ sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                      , list = Query.find [ dataPiece "lanes" ]
                      , want = [ Empty, Holds (dataPiece "board") ]
                      }
                    , { name = "a stack that left while a card is focused leaves an empty node before the next stack"
                      , page =
                            focusedOnC3 [ sessionIn "s1" "/work/shop" [ cardNamed "c1" ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                                |> loaded [ sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                      , list = Query.find [ class "board-stacks" ]
                      , want = [ Empty, Holds (dataPiece "stack") ]
                      }
                    , { name = "a flag and a source that left while a card is focused leave empty nodes before the next source"
                      , page =
                            focusedOnC3 [ flagged (sessionIn "s3" "/work/shop" [ { card | id = "c1", source = "build" }, cardNamed "c3" ]) ]
                                |> loaded [ sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                      , list = Query.find [ dataPiece "stack" ]
                      , want = [ Holds (class "shead"), Empty, Empty, Empty, Empty, Empty, Holds (dataPart "source"), Holds (dataPiece "send"), Holds (dataPart "remove") ]
                      }
                    , { name = "a card that left while a card is focused leaves an empty node before the next card"
                      , page =
                            focusedOnC3 [ sessionIn "s3" "/work/shop" [ cardNamed "c1", cardNamed "c3" ] ]
                                |> loaded [ sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                      , list = Query.find [ dataPart "source" ]
                      , want = [ Holds (dataPart "briefing"), Empty, Holds (id "card-c3") ]
                      }
                    , { name = "the focused card and the card before it, taken by one update, leave two empty nodes before the next card"
                      , page =
                            startBoardOf [ sessionIn "s3" "/work/shop" [ cardNamed "c1", cardNamed "c2", cardNamed "c3" ] ]
                                |> apply [ Page.ThreadsMsg (Threads.CardFocused "c2") ]
                                |> loaded [ sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                      , list = Query.find [ dataPart "source" ]
                      , want = [ Holds (dataPart "briefing"), Empty, Empty, Holds (id "card-c3") ]
                      }
                    , { name = "a card that left while no card is focused leaves no empty node"
                      , page =
                            startBoardOf [ sessionIn "s3" "/work/shop" [ cardNamed "c1", cardNamed "c3" ] ]
                                |> loaded [ sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                      , list = Query.find [ dataPart "source" ]
                      , want = [ Holds (dataPart "briefing"), Holds (id "card-c3") ]
                      }
                    , { name = "a page decoded from a saved model draws its cards with no empty nodes"
                      , page =
                            focusedOnC3 [ sessionIn "s3" "/work/shop" [ cardNamed "c1", cardNamed "c3" ] ]
                                |> loaded [ sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                                |> decodedFrom
                      , list = Query.find [ dataPart "source" ]
                      , want = [ Holds (dataPart "briefing"), Holds (id "card-c3") ]
                      }
                    ]
                )
            , test "the empty seats left while c3 was focused are gone after a board update with no card focused" <|
                \_ ->
                    let
                        left : Page.Model
                        left =
                            focusedOnC3 [ sessionIn "s3" "/work/shop" [ cardNamed "c1", cardNamed "c2", cardNamed "c3" ] ]
                                |> loaded [ sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]

                        unfocused : Page.Model
                        unfocused =
                            left |> apply [ Page.ThreadsMsg (Threads.CardFocused "gone"), Page.NoOp ]

                        updated : Page.Model
                        updated =
                            unfocused
                                |> apply [ boardAt 3 [ sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ] ]
                    in
                    ( viewing unfocused, viewing updated )
                        |> Expect.all
                            [ Tuple.first
                                >> Query.find [ dataPart "source" ]
                                >> childrenAre [ Holds (dataPart "briefing"), Empty, Empty, Holds (id "card-c3") ]
                            , Tuple.second
                                >> Query.find [ dataPart "source" ]
                                >> childrenAre [ Holds (dataPart "briefing"), Holds (id "card-c3") ]
                            ]
            , test "the empty seats left while c3 was focused are gone after a board update that follows c3's clicked Send landing" <|
                \_ ->
                    let
                        answeredC3 : Snapshot.Card
                        answeredC3 =
                            { answeredC1 | id = "c3" }

                        parkedC4 : Snapshot.Card
                        parkedC4 =
                            { card | id = "c4", status = Later }

                        landed : Page.Model
                        landed =
                            focusedOnC3 [ sessionIn "s3" "/work/shop" [ cardNamed "c1", answeredC3, parkedC4 ] ]
                                |> loaded [ sessionIn "s3" "/work/shop" [ answeredC3, parkedC4 ] ]
                                |> apply [ Page.ThreadsMsg (Threads.SendPressed "s3"), TestPage.replyLanded "page-1:1" 3 ]

                        updated : Page.Model
                        updated =
                            landed
                                |> apply
                                    [ TestPage.boardChanged
                                        { emptyBoard
                                            | seq = 3
                                            , sessions = [ sessionIn "s3" "/work/shop" [ { answeredC3 | status = Sent } ] ]
                                        }
                                    ]
                    in
                    ( viewing landed, viewing updated )
                        |> Expect.all
                            [ Tuple.first
                                >> Query.find [ dataPart "source" ]
                                >> childrenAre [ Holds (dataPart "briefing"), Empty, Empty, Holds (id "card-c4") ]
                            , Tuple.second
                                >> Query.find [ dataPart "source" ]
                                >> childrenAre [ Holds (dataPart "briefing"), Holds (id "card-c4") ]
                            ]
            ]
        , describe "after the owner's Send, cards are drawn in the order the keyboard goes, on the page and on one restored from it"
            (List.map orderRow
                [ { name = "a stack that a confirmed Send emptied, and a new card brought back, is drawn and kept last"
                  , before = [ sessionIn "s1" "/work/shop" [ answeredC1 ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                  , steps =
                        apply
                            [ Page.ThreadsMsg (Threads.SendKeyed "s1")
                            , TestPage.replyLanded "page-1:1" 2
                            , boardAt 3 [ sessionIn "s1" "/work/shop" [ sentC1, cardNamed "c4" ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                            ]
                  , want = [ "c3", "c4" ]
                  , startsAt = "c3"
                  }
                , { name = "a lane that a confirmed Send emptied, and a new card brought back, is drawn and kept last"
                  , before = [ sessionIn "s1" "/work/cafe" [ answeredC1 ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                  , steps =
                        apply
                            [ Page.ThreadsMsg (Threads.SendKeyed "s1")
                            , TestPage.replyLanded "page-1:1" 2
                            , boardAt 3 [ sessionIn "s1" "/work/cafe" [ sentC1, cardNamed "c4" ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                            ]
                  , want = [ "c3", "c4" ]
                  , startsAt = "c3"
                  }
                , { name = "a source that a confirmed Send emptied, and a new card brought back, is drawn and kept last in its stack"
                  , before = [ sessionIn "s1" "/work/shop" [ { answeredC1 | source = "build" }, { card | briefingDoc = [], id = "c2", source = "lint" } ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                  , steps =
                        apply
                            [ Page.ThreadsMsg (Threads.SendKeyed "s1")
                            , TestPage.replyLanded "page-1:1" 2
                            , boardAt 3 [ sessionIn "s1" "/work/shop" [ { sentC1 | source = "build" }, { card | briefingDoc = [], id = "c2", source = "lint" }, { card | briefingDoc = [], id = "c4", source = "build" } ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                            ]
                  , want = [ "c2", "c4", "c3" ]
                  , startsAt = "c2"
                  }
                , { name = "a new card of a source whose other card a confirmed Send took is drawn and kept after the card that stayed"
                  , before = [ sessionIn "s1" "/work/shop" [ answeredC1, cardNamed "c2" ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                  , steps =
                        apply
                            [ Page.ThreadsMsg (Threads.SendKeyed "s1")
                            , TestPage.replyLanded "page-1:1" 2
                            , boardAt 3 [ sessionIn "s1" "/work/shop" [ sentC1, cardNamed "c2", cardNamed "c4" ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                            ]
                  , want = [ "c2", "c4", "c3" ]
                  , startsAt = "c2"
                  }
                , { name = "a Send refused after a new card arrived while it was pending leaves every card where it was"
                  , before = [ sessionIn "s1" "/work/shop" [ answeredC1 ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                  , steps =
                        apply
                            [ Page.ThreadsMsg (Threads.SendKeyed "s1")
                            , boardAt 3 [ sessionIn "s1" "/work/shop" [ answeredC1, cardNamed "c4" ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                            , TestPage.replyRefused "page-1:1" "no"
                            ]
                  , want = [ "c1", "c4", "c3" ]
                  , startsAt = "c4"
                  }
                , { name = "a sent card that an older board shows again with a new card is drawn and kept last, ahead of the new one"
                  , before = [ sessionIn "s1" "/work/shop" [ answeredC1 ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                  , steps =
                        apply
                            [ Page.ThreadsMsg (Threads.SendKeyed "s1")
                            , TestPage.replyLanded "page-1:1" 3
                            , boardAt 2 [ sessionIn "s1" "/work/shop" [ answeredC1, cardNamed "c4" ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                            ]
                  , want = [ "c3", "c1", "c4" ]
                  , startsAt = "c3"
                  }
                , { name = "a sent card that an older board shows again, without the card that stayed in its source, is drawn and kept after the other source"
                  , before = [ sessionIn "s1" "/work/shop" [ { answeredC1 | source = "build" }, { card | briefingDoc = [], id = "c2", source = "lint" }, { card | briefingDoc = [], id = "c3", source = "build" } ] ]
                  , steps =
                        apply
                            [ Page.ThreadsMsg (Threads.SendKeyed "s1")
                            , TestPage.replyLanded "page-1:1" 3
                            , boardAt 2 [ sessionIn "s1" "/work/shop" [ { answeredC1 | source = "build" }, { card | briefingDoc = [], id = "c2", source = "lint" } ] ]
                            ]
                  , want = [ "c2", "c1" ]
                  , startsAt = "c2"
                  }
                , { name = "a sent card that shows again when a restored page drops its saved changes is drawn and kept last"
                  , before = [ sessionIn "s1" "/work/shop" [ answeredC1 ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                  , steps =
                        apply [ Page.ThreadsMsg (Threads.SendKeyed "s1"), TestPage.replyLanded "page-1:1" 2 ]
                            >> (\sent -> apply [ Page.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = Just (decodedFrom sent) }), Page.ThreadsMsg Threads.UndoKeyed ] TestPage.fresh)
                  , want = [ "c3", "c1" ]
                  , startsAt = "c3"
                  }
                ]
            )
        , test "each session is a stack in the inactive state with its session name" <|
            \_ ->
                viewingSessions [ session [ card ] ]
                    |> Query.find [ dataPiece "stack" ]
                    |> Expect.all
                        [ Query.has [ dataState "inactive" ]
                        , Query.find [ dataPart "session" ] >> Query.has [ exactText "s1" ]
                        ]
        , test "a stack shows a source with its briefing line for each source" <|
            \_ ->
                viewingSessions [ session [ card, { card | id = "c2", source = "story-2", briefingDoc = RichText.fromText "the README" } ] ]
                    |> Query.findAll [ dataPart "source" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.has [ text "story-1", text "the server story; the docs carry on" ]
                        , Query.index 1 >> Query.has [ text "story-2", text "the README" ]
                        ]
        , test "a stack counts its answered cards over all its cards, a parked card counting as left" <|
            \_ ->
                viewingSessions
                    [ session
                        [ { card | status = Answered, answer = "8080" }
                        , { card | id = "c2", status = Later }
                        , { card | id = "c3" }
                        ]
                    , sessionIn "s3" "/work/shop" [ { card | id = "c4" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "count" ] >> Query.index 0 >> TestQuery.countReads "1/3"
                        , Query.findAll [ dataPart "count" ] >> Query.index 1 >> TestQuery.countReads "0/1"
                        ]
        , test "the threads of an ended session stay on Threads" <|
            \_ ->
                (Main.init { flags | view = "board" } |> Tuple.first)
                    |> update (runningLoaded [ planning ])
                    |> update (runningLoaded [])
                    |> viewing
                    |> Expect.all
                        [ Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ dataPiece "card" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "card" ] >> Query.index 0 >> Query.has [ id "card-c1" ]
                        , Query.findAll [ dataPiece "card" ] >> Query.index 1 >> Query.has [ id "card-c2" ]
                        ]
        , test "a sent card leaves a stack's count" <|
            \_ ->
                viewingSessions
                    [ session
                        [ { card | status = Sent, answer = "8080" }
                        , { card | id = "c2" }
                        , { card | id = "c3" }
                        ]
                    ]
                    |> Query.find [ dataPart "count" ]
                    |> TestQuery.countReads "0/2"
        , test "a project is one board heading with its sessions' stacks inside it" <|
            \_ ->
                viewingSessions
                    [ sessionIn "s1" "/work/shop" [ { card | id = "c1" } ]
                    , sessionIn "s3" "/work/shop" [ { card | id = "c3" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ dataPiece "board" ] >> Query.count (Expect.equal 1)
                        , Query.find [ dataPiece "board" ] >> Query.find [ dataPart "project" ] >> Query.has [ tag "h2", exactText "/work/shop" ]
                        , Query.find [ dataPiece "board" ] >> Query.find [ class "board-stacks" ] >> Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 2)
                        ]
        , test "projects are headed once each in order of first appearance, with their sessions' cards grouped under them" <|
            \_ ->
                viewingSessions
                    [ sessionIn "s1" "/work/shop" [ { card | id = "c1", source = "story-1" } ]
                    , sessionIn "s2" "/work/blog" [ { card | id = "c2", source = "post-7" } ]
                    , sessionIn "s3" "/work/shop" [ { card | id = "c3", source = "story-4" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ dataPiece "board" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "board" ] >> Query.index 0 >> Query.has [ dataPart "project", text "/work/shop", id "card-c1", id "card-c3" ]
                        , Query.findAll [ dataPiece "board" ] >> Query.index 0 >> Query.hasNot [ id "card-c2" ]
                        , Query.findAll [ dataPiece "board" ] >> Query.index 1 >> Query.has [ dataPart "project", text "/work/blog", id "card-c2" ]
                        , Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ tag "h2" ] >> Query.index 0 >> Query.has [ text "/work/shop" ]
                        , Query.findAll [ tag "h2" ] >> Query.index 1 >> Query.has [ text "/work/blog" ]
                        , Query.findAll [ dataPiece "card" ] >> Query.index 0 >> Query.has [ id "card-c1" ]
                        , Query.findAll [ dataPiece "card" ] >> Query.index 1 >> Query.has [ id "card-c3" ]
                        , Query.findAll [ dataPiece "card" ] >> Query.index 2 >> Query.has [ id "card-c2" ]
                        , Query.findAll [ dataPiece "stack" ] >> Query.index 0 >> Query.has [ dataPart "session", text "s1", text "story-1", id "card-c1" ]
                        , Query.findAll [ dataPiece "stack" ] >> Query.index 1 >> Query.has [ dataPart "session", text "s3", text "story-4", id "card-c3" ]
                        , Query.findAll [ dataPiece "stack" ] >> Query.index 2 >> Query.has [ dataPart "session", text "s2", text "post-7", id "card-c2" ]
                        ]
        , test "projects keep the order of their first ask ever posted, even when that session is fully sent" <|
            \_ ->
                viewingSessions
                    [ sessionIn "s1" "/work/shop" [ { card | id = "c1", status = Sent, answer = "8080" } ]
                    , sessionIn "s2" "/work/blog" [ { card | id = "c2" } ]
                    , sessionIn "s3" "/work/shop" [ { card | id = "c3" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ tag "h2" ] >> Query.index 0 >> Query.has [ text "/work/shop" ]
                        , Query.findAll [ tag "h2" ] >> Query.index 1 >> Query.has [ text "/work/blog" ]
                        , Query.findAll [ dataPiece "board" ] >> Query.index 0 >> Query.has [ id "card-c3" ]
                        , Query.findAll [ dataPiece "board" ] >> Query.index 1 >> Query.has [ id "card-c2" ]
                        ]
        , test "a project whose sessions are all sent is not listed" <|
            \_ ->
                viewingSessions
                    [ sessionIn "s1" "/work/shop" [ { card | id = "c1", status = Sent, answer = "8080" } ]
                    , sessionIn "s2" "/work/blog" [ { card | id = "c2" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 1)
                        , Query.hasNot [ text "/work/shop" ]
                        , Query.has [ text "/work/blog" ]
                        ]
        , test "each listed session has a heading with its id" <|
            \_ ->
                viewingSessions
                    [ sessionIn "s1" "/work/shop" [ { card | id = "c1" } ]
                    , sessionIn "s3" "/work/shop" [ { card | id = "c3" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "stack" ] >> Query.index 0 >> Query.has [ dataPart "session", text "s1", id "card-c1" ]
                        , Query.findAll [ dataPart "session", text "s1" ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ dataPart "session", text "s3" ] >> Query.count (Expect.equal 1)
                        ]
        , test "a session with no cards or only sent cards is not listed, nor a project left with no listed session" <|
            \_ ->
                viewingSessions
                    [ sessionIn "s1" "/work/empty" []
                    , sessionIn "s2" "/work/done" [ { card | status = Sent, answer = "8080" } ]
                    , sessionIn "s3" "/work/live" [ { card | id = "c3" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 1)
                        , Query.has [ text "/work/live" ]
                        , Query.hasNot [ text "/work/empty" ]
                        , Query.hasNot [ text "/work/done" ]
                        , Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ dataPiece "send" ] >> Query.count (Expect.equal 1)
                        ]
        , describe "a waiting session"
            [ test "only its stack is flagged, with what it waits for and its message" <|
                \_ ->
                    viewingSessions [ waitingSession "permission prompt" [ { card | id = "c1" } ], sessionIn "s2" "/work/q" [ { card | id = "c2" } ] ]
                        |> Query.findAll [ dataPiece "stack" ]
                        |> Expect.all
                            [ Query.index 0 >> Query.find [ dataPart "waiting-for" ] >> Query.has [ exactText "waiting: permission prompt" ]
                            , Query.index 0 >> Query.find [ dataPart "waiting" ] >> Query.has [ text "I'll run the migration now." ]
                            , Query.index 1 >> Query.hasNot [ dataPart "waiting" ]
                            ]
            , test "with no card shown on the page it gets no stack and no flag" <|
                \_ ->
                    viewingSessions [ waitingSession "permission prompt" [ { card | id = "c1", status = Sent } ], sessionIn "s2" "/work/q" [ { card | id = "c2" } ] ]
                        |> Expect.all
                            [ Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 1)
                            , Query.hasNot [ dataPart "waiting" ]
                            ]
            , describe "after a changes reply"
                (List.map
                    (\( name, ( held, reply ), want ) ->
                        test name <|
                            \_ ->
                                update (TestPage.boardLoaded { emptyBoard | sessions = [ held [ card ] ] }) TestPage.fresh
                                    |> changed [ reply [] ]
                                    |> .board
                                    |> .sessions
                                    |> Expect.equal [ want [ card ] ]
                    )
                    [ ( "a session that starts to wait is flagged", ( session, waitingSession "permission prompt" ), waitingSession "permission prompt" )
                    , ( "a session that waits for something else says so", ( waitingSession "permission prompt", waitingSession "input needed" ), waitingSession "input needed" )
                    , ( "a session that waits no more loses its flag", ( waitingSession "permission prompt", session ), session )
                    ]
                )
            ]
        , describe "view rules no browser test runs"
            [ test "a card of an earlier source drawn below the cards shown shows its own briefing above it" <|
                \_ ->
                    let
                        briefed : String -> String -> String -> Snapshot.Card
                        briefed cardId source briefing =
                            { card | id = cardId, source = source, briefing = briefing, briefingDoc = RichText.fromText briefing }

                        build : Snapshot.Card
                        build =
                            briefed "c1" "build" "Before the port."

                        deploy : Snapshot.Card
                        deploy =
                            briefed "c2" "deploy" "Before the host."

                        laterBuild : Snapshot.Card
                        laterBuild =
                            briefed "c3" "build" "Before the branch."

                        briefingThenCard : String -> String -> Query.Single msg -> Expect.Expectation
                        briefingThenCard briefing cardId =
                            Query.children []
                                >> Expect.all
                                    [ Query.index 0 >> Query.has [ dataPart "briefing", containing [ text briefing ] ]
                                    , Query.index 1 >> Query.has [ id cardId ]
                                    ]
                    in
                    shownThen
                        [ session [ build, deploy ] ]
                        [ session [ build, laterBuild, deploy ] ]
                        |> viewing
                        |> Query.findAll [ dataPart "source" ]
                        |> Expect.all
                            [ Query.count (Expect.equal 3)
                            , Query.index 0 >> briefingThenCard "Before the port." "card-c1"
                            , Query.index 2 >> briefingThenCard "Before the branch." "card-c3"
                            ]
            , test "a picked card that is focused keeps keycaps a and b and shows no go back" <|
                \_ ->
                    viewAfter
                        [ TestPage.boardLoaded { emptyBoard | sessions = [ session [ { card | status = Answered, answer = "8080" } ] ] }
                        , Page.ThreadsMsg (Threads.CardFocused "c1")
                        ]
                        |> Query.find [ id "card-c1" ]
                        |> Expect.all
                            [ Query.has [ dataState "answered, picked", attribute (Html.Attributes.attribute "data-place" "focused") ]
                            , Query.find [ class "options" ]
                                >> Query.findAll [ tag "button" ]
                                >> Expect.all
                                    [ Query.index 0 >> Query.has [ containing [ keycapOf "a" ] ]
                                    , Query.index 1 >> Query.has [ containing [ keycapOf "b" ] ]
                                    ]
                            , Query.hasNot [ text "go back" ]
                            ]
            , test "a stack of two sources has one S-s keycap, and the other source's card has no keycap" <|
                \_ ->
                    viewAfter
                        [ TestPage.boardLoaded { emptyBoard | sessions = [ session [ card, { card | id = "c2" }, { card | id = "c3", source = "story-2" } ] ] }
                        , Page.ThreadsMsg (Threads.CardFocused "c1")
                        ]
                        |> Expect.all
                            [ Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 1)
                            , Query.findAll [ dataPart "source" ] >> Query.count (Expect.equal 2)
                            , Query.findAll [ keycapOf "S-s" ] >> Query.count (Expect.equal 1)
                            , Query.hasNot [ dataPart "stack-keys" ]
                            , Query.find [ id "card-c3" ] >> Query.has [ attribute (Html.Attributes.attribute "data-place" "none") ]
                            , Query.find [ id "card-c3" ] >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
                            ]
            , describe "a typed answer that holds a colon"
                (List.map
                    (\{ name, shown, answer } ->
                        test name <|
                            \_ ->
                                viewAfter
                                    (TestPage.boardLoaded { emptyBoard | sessions = [ session [ card, { card | id = "c2", options = [ "use http://y:90", "no" ] } ] ] }
                                        :: shown
                                        ++ [ Page.ThreadsMsg (Threads.TypedChanged "c2" answer) ]
                                    )
                                    |> Query.find [ id "card-c2" ]
                                    |> Query.find [ tag "textarea" ]
                                    |> Query.has [ attribute (Html.Attributes.value answer) ]
                    )
                    [ { name = "the field holds all of it with no option's details shown", shown = [], answer = "3: use http://x:80" }
                    , { name = "the field holds all of it beside a shown option whose text holds a colon", shown = [ Page.ThreadsMsg (Threads.OptionDetailsKeyed "c2" "use http://y:90") ], answer = "retry" }
                    ]
                )
            , test "text typed in a field and left answers nothing, and shows no Answered label and no typed answer" <|
                \_ ->
                    let
                        focused : Page.Model
                        focused =
                            appliedTo [ TestPage.boardLoaded { emptyBoard | seq = 2, sessions = [ session threeCards ] }, Page.ThreadsMsg (Threads.FieldFocused "c3") ]

                        written : Page.Model
                        written =
                            update (Page.ThreadsMsg (Threads.TypedChanged "c3" "retry twice")) focused

                        left : Page.Model
                        left =
                            update (Page.ThreadsMsg (Threads.FieldBlurred "c3")) written
                    in
                    Expect.all
                        [ \_ -> Main.requestsFor focused (Page.ThreadsMsg (Threads.TypedChanged "c3" "retry twice")) |> Expect.equal []
                        , \_ -> Main.requestsFor written (Page.ThreadsMsg (Threads.FieldBlurred "c3")) |> Expect.equal []
                        , \_ ->
                            viewing left
                                |> Query.find [ id "card-c3" ]
                                |> Expect.all
                                    [ Query.has [ dataState "open" ]
                                    , Query.hasNot [ class "answered-label" ]
                                    , Query.hasNot [ class "typed-answer" ]
                                    , Query.hasNot [ text "retry twice" ]
                                    , Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "retry twice") ]
                                    ]
                        ]
                        ()
            ]
        ]


{-| Session s1 waiting for this, with these cards.
-}
waitingSession : String -> List Snapshot.Card -> Snapshot.Session
waitingSession waitingFor cards =
    let
        base : Snapshot.Session
        base =
            session cards
    in
    { base | waiting = Just { waitingFor = waitingFor, message = "I'll run the migration now.", messageDoc = RichText.fromText "I'll run the migration now." } }


{-| A page before the Send's steps and what it holds after them: the card ids in
page order, and the card the first j goes to.
-}
type alias OrderRow =
    { name : String
    , before : List Snapshot.Session
    , steps : Page.Model -> Page.Model
    , want : List String
    , startsAt : String
    }


orderRow : OrderRow -> Test
orderRow row =
    test row.name <|
        \_ ->
            startBoardOf row.before
                |> row.steps
                |> Expect.all
                    [ viewing >> cardsDrawn row.want
                    , .threads >> .order >> List.concatMap Tuple.second >> List.concatMap Tuple.second >> List.concatMap .ids >> Expect.equal row.want
                    , apply [ Page.ThreadsMsg (Threads.CardFocused "gone") ] >> pressedJ >> Expect.equal (Ok (Page.ThreadsMsg (Threads.CardMoved row.startsAt)))
                    , decodedFrom >> viewing >> cardsDrawn row.want
                    ]


{-| What j gives: with a focused card that is not shown, the first open card in
the order the keyboard goes.
-}
pressedJ : Page.Model -> Result Decode.Error Page.Msg
pressedJ m =
    Decode.decodeValue (PageKeys.cardKeyDecoder m)
        (Encode.object
            [ ( "key", Encode.string "j" )
            , ( "ctrlKey", Encode.bool False )
            , ( "altKey", Encode.bool False )
            , ( "metaKey", Encode.bool False )
            , ( "shiftKey", Encode.bool False )
            , ( "target", Encode.object [ ( "tagName", Encode.string "BODY" ), ( "isContentEditable", Encode.bool False ) ] )
            ]
        )


cardsDrawn : List String -> Query.Single msg -> Expect.Expectation
cardsDrawn ids =
    Query.findAll [ dataPiece "card" ]
        >> Expect.all
            (Query.count (Expect.equal (List.length ids))
                :: List.indexedMap (\index cardId -> Query.index index >> Query.has [ id ("card-" ++ cardId) ]) ids
            )


focusedOnC3 : List Snapshot.Session -> Page.Model
focusedOnC3 sessions =
    startBoardOf sessions
        |> apply [ Page.ThreadsMsg (Threads.CardFocused "c3") ]


flagged : Snapshot.Session -> Snapshot.Session
flagged base =
    { base | waiting = (waitingSession "permission prompt" []).waiting }


positionOf : String -> String -> Query.Single Page.Msg -> Expect.Expectation
positionOf cardId position view =
    view
        |> Query.find [ id ("card-" ++ cardId) ]
        |> Query.find [ class "position" ]
        |> Query.has [ exactText position ]


typingInC1 : Page.Model
typingInC1 =
    apply [ Page.ThreadsMsg (Threads.FieldFocused "c1"), Page.ThreadsMsg (Threads.TypedChanged "c1" "80") ] withBoard
