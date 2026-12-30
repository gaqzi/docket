module Threads.BriefingSetTest exposing (suite)

{-| Asks stand together by source, topic and briefing: what stands over each
thread when a session asks again under the same source.
-}

import Dict
import Expect
import Fixtures exposing (emptyBoard, emptySession)
import Kit.RichText as RichText
import Page.Page as Page
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (exactText)
import TestPage exposing (apply, viewing)
import TestQuery exposing (dataPart)
import Threads.Threads as Threads


suite : Test
suite =
    describe "asks a session adds later"
        [ laterAsks
        , followUps
        ]


laterAsks : Test
laterAsks =
    describe "of a source with threads that wait"
        [ describe "while the page is open"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            List.foldl asked ( 1, opened (List.take 1 row.cards) ) (laterBoards row.cards)
                                |> Tuple.second
                                |> stands row.want
                )
                [ { name = "bring a briefing of their own, below the earlier one"
                  , cards = [ cards "c1", prices "c2" ]
                  , want = [ ( Just "Cards are next.", [ "c1" ] ), ( Just "Prices are next.", [ "c2" ] ) ]
                  }
                , { name = "with the same briefing stand below, the briefing shown once"
                  , cards = [ cards "c1", cards "c2" ]
                  , want = [ ( Just "Cards are next.", [ "c1", "c2" ] ) ]
                  }
                , { name = "that repeat an earlier briefing, with another set between, stand in a set of their own at the end"
                  , cards = [ cards "c1", prices "c2", cards "c3" ]
                  , want =
                        [ ( Just "Cards are next.", [ "c1" ] )
                        , ( Just "Prices are next.", [ "c2" ] )
                        , ( Just "Cards are next.", [ "c3" ] )
                        ]
                  }
                ]
            )
        , describe "made before the page was opened"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened row.cards
                                |> stands row.want
                )
                [ { name = "bring a briefing of their own"
                  , cards = [ cards "c1", prices "c2" ]
                  , want = [ ( Just "Cards are next.", [ "c1" ] ), ( Just "Prices are next.", [ "c2" ] ) ]
                  }
                , { name = "with a repeated briefing join its set, and the sets stand in the order first asked"
                  , cards = [ cards "c1", prices "c2", cards "c3" ]
                  , want = [ ( Just "Cards are next.", [ "c1", "c3" ] ), ( Just "Prices are next.", [ "c2" ] ) ]
                  }
                , { name = "keep the sets of a source together within its topic"
                  , cards = [ topical (cards "c1"), topical (other "c2"), topical (prices "c3") ]
                  , want =
                        [ ( Just "Cards are next.", [ "c1" ] )
                        , ( Just "Prices are next.", [ "c3" ] )
                        , ( Just "Mail is next.", [ "c2" ] )
                        ]
                  }
                ]
            )
        , test "two sets of one topic, one after the other, have one heading of it" <|
            \_ ->
                opened [ topical (cards "c1"), topical (prices "c2") ]
                    |> viewing
                    |> Query.findAll [ dataPart "topic" ]
                    |> Query.count (Expect.equal 1)
        , test "leave what the owner types, and the field it is typed in, where they are" <|
            \_ ->
                opened [ cards "c1" ]
                    |> apply
                        [ Page.ThreadsMsg (Threads.FieldFocused "c1")
                        , Page.ThreadsMsg (Threads.TypedChanged "c1" "Provider A")
                        , TestPage.boardChanged (snapshotOf 2 [ cards "c1", prices "c2" ])
                        ]
                    |> Expect.all
                        [ .threads >> .typing >> Expect.equal (Just "c1")
                        , .threads >> .typed >> Expect.equal (Dict.fromList [ ( "c1", "Provider A" ) ])
                        ]
        , test "take their briefing along when their last thread is sent, and the other set stays" <|
            \_ ->
                opened [ cards "c1", prices "c2" ]
                    |> apply [ TestPage.boardChanged (snapshotOf 2 [ sent (cards "c1"), prices "c2" ]) ]
                    |> stands [ ( Just "Prices are next.", [ "c2" ] ) ]
        ]


followUps : Test
followUps =
    describe "that follow up a thread"
        [ test "bring their briefing under it, and the threads after it have their source's name again" <|
            \_ ->
                opened [ cards "c1", cards "c2", following "c1" (prices "c3") ]
                    |> stands
                        [ ( Just "Cards are next.", [ "c1" ] )
                        , ( Just "Prices are next.", [ "c3" ] )
                        , ( Nothing, [ "c2" ] )
                        ]
        ]


{-| Each source of the page in order: the first line of its briefing, Nothing
for its name alone, and its threads.
-}
stands : List ( Maybe String, List String ) -> Page.Model -> Expect.Expectation
stands want model =
    viewing model
        |> Query.findAll [ dataPart "source" ]
        |> Expect.all (Query.count (Expect.equal (List.length want)) :: List.indexedMap (\index one -> Query.index index >> shows one) want)


shows : ( Maybe String, List String ) -> Query.Single Page.Msg -> Expect.Expectation
shows ( line, threads ) =
    Expect.all
        (lineReads line
            :: (Query.findAll [ dataPart "question" ] >> Query.count (Expect.equal (List.length threads)))
            :: List.indexedMap
                (\at thread -> Query.findAll [ dataPart "question" ] >> Query.index at >> Query.has [ exactText thread ])
                threads
        )


lineReads : Maybe String -> Query.Single Page.Msg -> Expect.Expectation
lineReads line =
    case line of
        Just words ->
            Query.find [ dataPart "first-line" ] >> Query.has [ exactText words ]

        Nothing ->
            Expect.all
                [ Query.has [ dataPart "source-name" ]
                , Query.hasNot [ dataPart "first-line" ]
                ]


{-| The boards of the calls after the first, one call each.
-}
laterBoards : List Snapshot.Card -> List (List Snapshot.Card)
laterBoards all =
    List.map (\count -> List.take count all) (List.range 2 (List.length all))


asked : List Snapshot.Card -> ( Int, Page.Model ) -> ( Int, Page.Model )
asked board ( seq, model ) =
    ( seq + 1, apply [ TestPage.boardChanged (snapshotOf (seq + 1) board) ] model )


opened : List Snapshot.Card -> Page.Model
opened all =
    TestPage.fresh |> apply [ TestPage.boardLoaded (snapshotOf 1 all) ]


snapshotOf : Int -> List Snapshot.Card -> Snapshot.Snapshot
snapshotOf seq all =
    { emptyBoard | seq = seq, sessions = [ { emptySession | cards = all } ] }


briefed : String -> String -> String -> Snapshot.Card
briefed source briefing id =
    let
        card : Snapshot.Card
        card =
            Fixtures.card
    in
    { card | id = id, question = id, source = source, briefing = briefing, briefingDoc = RichText.fromText briefing }


cards : String -> Snapshot.Card
cards =
    briefed "card-payments" "Cards are next."


prices : String -> Snapshot.Card
prices =
    briefed "card-payments" "Prices are next."


other : String -> Snapshot.Card
other =
    briefed "mail" "Mail is next."


topical : Snapshot.Card -> Snapshot.Card
topical card =
    { card | topic = "checkout" }


sent : Snapshot.Card -> Snapshot.Card
sent card =
    { card | status = Sent }


following : String -> Snapshot.Card -> Snapshot.Card
following thread card =
    { card | follows = Just { card = thread, question = thread, answer = "yes" } }
