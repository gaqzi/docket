module Threads.BriefingSetTest exposing (suite)

{-| Asks stand together by source, topic and briefing: what stands over each
thread when a session asks again under the same source.
-}

import Dict
import Expect
import Fixtures exposing (emptyBoard, emptySession)
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.RichText as RichText
import Page.Page as Page
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (exactText, tag)
import TestPage exposing (apply, viewing)
import TestQuery exposing (dataPart, openAttribute)
import Threads.Threads as Threads


suite : Test
suite =
    describe "asks a session adds later"
        [ laterAsks
        , followUps
        , folds
        , reports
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
                  , want = [ ( "Cards are next.", [ "c1" ] ), ( "Prices are next.", [ "c2" ] ) ]
                  }
                , { name = "with the same briefing stand below, the briefing shown once"
                  , cards = [ cards "c1", cards "c2" ]
                  , want = [ ( "Cards are next.", [ "c1", "c2" ] ) ]
                  }
                , { name = "that repeat an earlier briefing, with another set between, stand in a set of their own at the end"
                  , cards = [ cards "c1", prices "c2", cards "c3" ]
                  , want =
                        [ ( "Cards are next.", [ "c1" ] )
                        , ( "Prices are next.", [ "c2" ] )
                        , ( "Cards are next.", [ "c3" ] )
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
                  , want = [ ( "Cards are next.", [ "c1" ] ), ( "Prices are next.", [ "c2" ] ) ]
                  }
                , { name = "with a repeated briefing join its set, and the sets stand in the order first asked"
                  , cards = [ cards "c1", prices "c2", cards "c3" ]
                  , want = [ ( "Cards are next.", [ "c1", "c3" ] ), ( "Prices are next.", [ "c2" ] ) ]
                  }
                , { name = "keep the sets of a source together within its topic"
                  , cards = [ topical (cards "c1"), topical (other "c2"), topical (prices "c3") ]
                  , want =
                        [ ( "Cards are next.", [ "c1" ] )
                        , ( "Prices are next.", [ "c3" ] )
                        , ( "Mail is next.", [ "c2" ] )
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
                    |> stands [ ( "Prices are next.", [ "c2" ] ) ]
        ]


followUps : Test
followUps =
    describe "that follow up a thread"
        [ describe "draw no briefing whole twice: further down it is its source and first line"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened (List.map long row.cards)
                                |> Expect.all
                                    [ stands row.want
                                    , viewing >> Query.findAll [ dataPart "rest" ] >> Query.count (Expect.equal 2)
                                    ]
                )
                [ { name = "over the threads after a follow-up with a briefing of its own"
                  , cards = [ cards "c1", cards "c2", following "c1" (prices "c3") ]
                  , want = [ ( "Cards are next.", [ "c1" ] ), ( "Prices are next.", [ "c3" ] ), ( "Cards are next.", [ "c2" ] ) ]
                  }
                , { name = "over a follow-up that repeats an earlier briefing"
                  , cards = [ cards "c1", prices "c2", following "c2" (cards "c3") ]
                  , want = [ ( "Cards are next.", [ "c1" ] ), ( "Prices are next.", [ "c2" ] ), ( "Cards are next.", [ "c3" ] ) ]
                  }
                , { name = "over later asks with the briefing that a follow-up drew higher up"
                  , cards = [ cards "c1", following "c1" (prices "c2"), prices "c3" ]
                  , want = [ ( "Cards are next.", [ "c1" ] ), ( "Prices are next.", [ "c2" ] ), ( "Prices are next.", [ "c3" ] ) ]
                  }
                ]
            )
        ]


folds : Test
folds =
    describe "a folded briefing"
        [ describe "with the page's first briefing folded, later boards leave open and folded"
            (List.map foldRow
                [ { name = "that briefing only, not a later one of its source"
                  , cards = [ cards "c1" ]
                  , later = [ [ cards "c1", prices "c2" ] ]
                  , want = [ False, True ]
                  }
                , { name = "one set's own, not that of a later set with the same words"
                  , cards = [ cards "c1" ]
                  , later = [ [ cards "c1", prices "c2" ], [ cards "c1", prices "c2", cards "c3" ] ]
                  , want = [ False, True, True ]
                  }
                , { name = "the set's, when its first thread is sent"
                  , cards = [ cards "c1", cards "c2" ]
                  , later = [ [ sent (cards "c1"), cards "c2" ] ]
                  , want = [ False ]
                  }
                , { name = "that of the threads after a follow-up, when those before it are sent"
                  , cards = [ cards "c1", cards "c2", following "c1" (prices "c3") ]
                  , later = [ [ sent (cards "c1"), cards "c2", sent (prices "c3") ] ]
                  , want = [ False ]
                  }
                , { name = "that of a follow-up with the same words, once it draws the briefing"
                  , cards = [ cards "c1", other "c2", following "c2" (cards "c3") ]
                  , later = [ [ sent (cards "c1"), other "c2", following "c2" (cards "c3") ] ]
                  , want = [ True, False ]
                  }
                , { name = "not that of a follow-up of another source with the same words"
                  , cards = [ cards "c1", other "c2", following "c2" (briefed "receipts" "Cards are next." "c3") ]
                  , later = []
                  , want = [ False, True, True ]
                  }
                , { name = "that of later asks with the same words, after a follow-up that has them too"
                  , cards = [ cards "c1", following "c1" (cards "c2") ]
                  , later = [ [ cards "c1", following "c1" (cards "c2"), cards "c3" ], [ sent (cards "c1"), sent (cards "c2"), cards "c3" ] ]
                  , want = [ False ]
                  }
                , { name = "the set's, not that of its first thread that was sent and comes back at the end"
                  , cards = [ cards "c1", cards "c2", prices "c3" ]
                  , later = [ [ sent (cards "c1"), cards "c2", prices "c3" ], [ cards "c1", cards "c2", prices "c3" ] ]
                  , want = [ False, True, True ]
                  }
                , { name = "the set's, not that of later asks with the same words, after a follow-up that repeats its first line"
                  , cards = [ cards "c1", prices "c2", following "c2" (cards "c3") ]
                  , later = [ [ cards "c1", prices "c2", following "c2" (cards "c3"), cards "c4" ] ]
                  , want = [ False, True, False, True ]
                  }
                ]
            )
        , test "is not that of asks that repeat its words after a follow-up with other words" <|
            \_ ->
                opened [ cards "c1", following "c1" (prices "c2") ]
                    |> changed 2 [ cards "c1", following "c1" (prices "c2"), cards "c3" ]
                    |> stands
                        [ ( "Cards are next.", [ "c1" ] )
                        , ( "Prices are next.", [ "c2" ] )
                        , ( "Cards are next.", [ "c3" ] )
                        ]
        ]


type alias FoldRow =
    { name : String
    , cards : List Snapshot.Card
    , later : List (List Snapshot.Card)
    , want : List Bool
    }


foldRow : FoldRow -> Test
foldRow row =
    test row.name <|
        \_ ->
            List.foldl (\board ( seq, model ) -> ( seq + 1, changed (seq + 1) (List.map long board) model ))
                ( 1, fold 0 (opened (List.map long row.cards)) )
                row.later
                |> Tuple.second
                |> open_ row.want


reports : Test
reports =
    describe "a report"
        [ test "opens with the one folded set of a source folded, also when its first thread was sent before" <|
            \_ ->
                opened [ long (cards "c1"), long (cards "c2"), long (prices "c3") ]
                    |> fold 0
                    |> changed 2 [ sent (cards "c1"), long (cards "c2"), long (prices "c3") ]
                    |> Page.encodeModel
                    |> Decode.decodeValue Page.modelDecoder
                    |> Result.map (open_ [ False, True ])
                    |> Result.withDefault (Expect.fail "the report did not decode")
        , describe "saved before sets were kept, draws"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened (List.map long row.cards)
                                |> Page.encodeModel
                                |> Decode.decodeValue (Decode.dict Decode.value)
                                |> Result.map (Dict.insert "layout" (layoutWithoutSets row.groups) >> Encode.dict identity identity)
                                |> Result.andThen (Decode.decodeValue Page.modelDecoder)
                                |> Result.map
                                    (Expect.all
                                        [ stands row.want
                                        , viewing >> Query.findAll [ dataPart "rest" ] >> Query.count (Expect.equal row.whole)
                                        ]
                                    )
                                |> Result.withDefault (Expect.fail "the report did not decode")
                )
                [ { name = "each briefing of a source with a follow-up"
                  , cards = [ cards "c1", following "c1" (prices "c2") ]
                  , groups = [ group "card-payments" [ "c1" ], under "c1" "card-payments" [ "c2" ] ]
                  , want = [ ( "Cards are next.", [ "c1" ] ), ( "Prices are next.", [ "c2" ] ) ]
                  , whole = 2
                  }
                , { name = "each briefing of threads that stood together under the first one's, in the order they stood"
                  , cards = [ cards "c1", prices "c2", prices "c3" ]
                  , groups = [ group "card-payments" [ "c1", "c2", "c3" ] ]
                  , want = [ ( "Cards are next.", [ "c1" ] ), ( "Prices are next.", [ "c2", "c3" ] ) ]
                  , whole = 2
                  }
                , { name = "a briefing whole in each place its source stood in"
                  , cards = [ cards "c1", other "c2", cards "c3" ]
                  , groups = [ group "card-payments" [ "c1" ], group "mail" [ "c2" ], group "card-payments" [ "c3" ] ]
                  , want = [ ( "Cards are next.", [ "c1" ] ), ( "Mail is next.", [ "c2" ] ), ( "Cards are next.", [ "c3" ] ) ]
                  , whole = 3
                  }
                , { name = "a briefing whole once over the threads around a follow-up"
                  , cards = [ cards "c1", cards "c2", following "c1" (prices "c3") ]
                  , groups = [ group "card-payments" [ "c1" ], under "c1" "card-payments" [ "c3" ], group "card-payments" [ "c2" ] ]
                  , want = [ ( "Cards are next.", [ "c1" ] ), ( "Prices are next.", [ "c3" ] ), ( "Cards are next.", [ "c2" ] ) ]
                  , whole = 2
                  }
                , { name = "a briefing whole once when a follow-up whose thread was sent heads its threads"
                  , cards = [ cards "c2", following "c1" (cards "c3"), following "c3" (prices "c4") ]
                  , groups = [ under "c1" "card-payments" [ "c3" ], under "c3" "card-payments" [ "c4" ], group "card-payments" [ "c2" ] ]
                  , want = [ ( "Cards are next.", [ "c3" ] ), ( "Prices are next.", [ "c4" ] ), ( "Cards are next.", [ "c2" ] ) ]
                  , whole = 2
                  }
                ]
            )
        ]


{-| The one stack's layout as a report saved before sets were kept has it.
-}
layoutWithoutSets : List (List ( String, Encode.Value )) -> Encode.Value
layoutWithoutSets groups =
    Encode.list Encode.object
        [ [ ( "project", Encode.string emptySession.project )
          , ( "stacks", Encode.list Encode.object [ [ ( "session", Encode.string "s1" ), ( "groups", Encode.list Encode.object groups ) ] ] )
          ]
        ]


{-| A group of that layout: a source's threads, and one put under a thread.
-}
group : String -> List String -> List ( String, Encode.Value )
group source ids =
    [ ( "source", Encode.string source ), ( "ids", Encode.list Encode.string ids ) ]


under : String -> String -> List String -> List ( String, Encode.Value )
under thread source ids =
    group source ids ++ [ ( "follows", Encode.string thread ) ]


{-| The page after the owner folds the briefing of the source at that place.
-}
fold : Int -> Page.Model -> Page.Model
fold place model =
    viewing model
        |> Query.findAll [ dataPart "briefing" ]
        |> Query.index place
        |> Event.simulate (Event.custom "toggle" (Encode.object [ ( "target", Encode.object [ ( "open", Encode.bool False ) ] ) ]))
        |> Event.toResult
        |> Result.map (\msg -> apply [ msg ] model)
        |> Result.withDefault model


{-| Whether each source of the page stands open.
-}
open_ : List Bool -> Page.Model -> Expect.Expectation
open_ want model =
    let
        is : Bool -> Query.Single Page.Msg -> Expect.Expectation
        is isOpen =
            if isOpen then
                Query.has [ tag "details", openAttribute ]

            else
                Query.hasNot [ openAttribute ]
    in
    viewing model
        |> Query.findAll [ dataPart "briefing" ]
        |> Expect.all
            (Query.count (Expect.equal (List.length want))
                :: List.indexedMap (\index isOpen -> Query.index index >> is isOpen) want
            )


changed : Int -> List Snapshot.Card -> Page.Model -> Page.Model
changed seq all =
    apply [ TestPage.boardChanged (snapshotOf seq all) ]


long : Snapshot.Card -> Snapshot.Card
long card =
    let
        briefing : String
        briefing =
            card.briefing ++ "\nOne decision is left."
    in
    { card | briefing = briefing, briefingDoc = RichText.fromText briefing }


{-| Each source of the page in order: the first line of its briefing, and its
threads.
-}
stands : List ( String, List String ) -> Page.Model -> Expect.Expectation
stands want model =
    viewing model
        |> Query.findAll [ dataPart "source" ]
        |> Expect.all (Query.count (Expect.equal (List.length want)) :: List.indexedMap (\index one -> Query.index index >> shows one) want)


shows : ( String, List String ) -> Query.Single Page.Msg -> Expect.Expectation
shows ( line, threads ) =
    Expect.all
        (lineReads line
            :: (Query.findAll [ dataPart "question" ] >> Query.count (Expect.equal (List.length threads)))
            :: List.indexedMap
                (\at thread -> Query.findAll [ dataPart "question" ] >> Query.index at >> Query.has [ exactText thread ])
                threads
        )


lineReads : String -> Query.Single Page.Msg -> Expect.Expectation
lineReads words =
    Query.find [ dataPart "first-line" ] >> Query.has [ exactText words ]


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
    { emptyBoard | seq = seq, sessions = [ { emptySession | session = "s1", cards = all } ] }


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
