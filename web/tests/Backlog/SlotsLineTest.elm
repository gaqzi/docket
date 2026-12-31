module Backlog.SlotsLineTest exposing (suite)

{-| The line under the scheduler's switch that says how many slots are taken and
what keeps the free ones empty, driven through the page: the words it makes of
the counts docket sends.
-}

import Expect exposing (Expectation)
import Fixtures
import Json.Decode as Decode
import Json.Encode as Encode
import Page.Page as Page
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector as Selector
import TestPage exposing (apply, viewing)
import TestQuery exposing (dataPart, dataPiece)


suite : Test
suite =
    describe "the scheduler's line of the slots"
        [ describe "says how many are taken, and why a free one starts nothing"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply [ loaded row.board, Page.TabOpened "backlog" ] TestPage.fresh
                                |> lineReads row.want
                )
                [ { name = "no reason before a pass", board = { five | held = Nothing }, want = "5 of 8 slots taken." }
                , { name = "slots for one too", board = { five | taken = 0, of_ = 1, held = Nothing }, want = "0 of 1 slots taken." }
                , { name = "nothing that can start", board = five, want = "5 of 8 slots taken. Nothing else can start." }
                , { name = "the counts", board = counting [ ( "waiting", 14 ), ( "startedBefore", 2 ), ( "workedOn", 1 ) ], want = "5 of 8 slots taken. Of the beads marked ready, 14 wait for another bead, 2 were started before and 1 is being worked on." }
                , { name = "each count of one", board = counting [ ( "waiting", 1 ), ( "startedBefore", 1 ), ( "workedOn", 1 ), ( "onHold", 1 ), ( "inUnmarkedEpic", 1 ) ], want = "5 of 8 slots taken. Of the beads marked ready, 1 waits for another bead, 1 was started before, 1 is being worked on, 1 is on hold and 1 is in an epic that is not marked ready." }
                , { name = "each count of more than one", board = counting [ ( "workedOn", 2 ), ( "onHold", 3 ), ( "inUnmarkedEpic", 18 ) ], want = "5 of 8 slots taken. Of the beads marked ready, 2 are being worked on, 3 are on hold and 18 are in an epic that is not marked ready." }
                , { name = "the beads that can never start, one of each, after the rest", board = counting [ ( "inUnmarkedEpic", 1 ), ( "noMarkedSubEpic", 1 ), ( "storyBesideSubEpics", 1 ), ( "emptyEpic", 1 ) ], want = "5 of 8 slots taken. Of the beads marked ready, 1 is in an epic that is not marked ready, 1 is an epic with no marked sub-epic, 1 is a story beside sub-epics and 1 is an epic with nothing open in it." }
                , { name = "more than one of each that can never start", board = counting [ ( "noMarkedSubEpic", 2 ), ( "storyBesideSubEpics", 3 ), ( "emptyEpic", 4 ) ], want = "5 of 8 slots taken. Of the beads marked ready, 2 are epics with no marked sub-epic, 3 are stories beside sub-epics and 4 are epics with nothing open in them." }
                , { name = "a single count", board = counting [ ( "waiting", 1 ) ], want = "5 of 8 slots taken. Of the beads marked ready, 1 waits for another bead." }
                , { name = "one that starts next", board = counting [ ( "startable", 1 ) ], want = "5 of 8 slots taken. 1 more is ready and starts when docket looks next." }
                , { name = "more that start next, after the counts", board = counting [ ( "onHold", 1 ), ( "startable", 3 ) ], want = "5 of 8 slots taken. Of the beads marked ready, 1 is on hold. 3 more are ready and start when docket looks next." }
                , { name = "a refused start", board = { five | held = Just (held [] (Just ( "al-g", "no space left" )) []) }, want = "5 of 8 slots taken. al-g could not be started: no space left" }
                , { name = "everything, in order", board = { five | held = Just (held [ ( "waiting", 2 ), ( "startable", 1 ) ] (Just ( "al-g", "no space left" )) [ "shop" ]) }, want = "5 of 8 slots taken. Of the beads marked ready, 2 wait for another bead. 1 more is ready and starts when docket looks next. al-g could not be started: no space left. The beads of shop could not be read." }
                , { name = "a refusal that ends its own sentence", board = { five | held = Just (held [] (Just ( "al-g", "It is full." )) [ "shop" ]) }, want = "5 of 8 slots taken. al-g could not be started: It is full. The beads of shop could not be read." }
                , { name = "two projects that cannot be read", board = { five | held = Just (held [] Nothing [ "shop", "till" ]) }, want = "5 of 8 slots taken. The beads of shop and till could not be read." }
                , { name = "three projects that cannot be read", board = { five | held = Just (held [] Nothing [ "shop", "till", "yard" ]) }, want = "5 of 8 slots taken. The beads of shop, till and yard could not be read." }
                , { name = "a pass that stopped early", board = { five | held = Just stopped }, want = "5 of 8 slots taken. Docket could not look for work: rex could not list the windows of session docket: no server running" }
                , { name = "all taken, no reason", board = { five | taken = 8, held = Just stopped }, want = "8 of 8 slots taken." }
                , { name = "more taken than there are, no reason", board = { five | taken = 5, of_ = 3 }, want = "5 of 3 slots taken." }
                , { name = "no slots", board = { five | taken = 0, of_ = 0 }, want = "0 of 0 slots taken." }
                , { name = "the scheduler off, no reason", board = { five | on = False }, want = "5 of 8 slots taken." }
                ]
            )
        , test "drops the reason as soon as you switch the scheduler off" <|
            \_ ->
                apply [ loaded five, Page.TabOpened "backlog", Page.SchedulerPressed False ] TestPage.fresh
                    |> lineReads "5 of 8 slots taken."
        , test "stands below the switch and what stands by it" <|
            \_ ->
                apply [ loaded five, Page.TabOpened "backlog" ] TestPage.fresh
                    |> viewing
                    |> Query.find [ dataPiece "scheduler" ]
                    |> Query.children []
                    |> Query.index -1
                    |> Query.has [ dataPart "slots-line" ]
        , test "is not drawn for a snapshot saved before docket counted the slots taken" <|
            \_ ->
                apply [ loadedWithout, Page.TabOpened "backlog" ] TestPage.fresh
                    |> viewing
                    |> Query.findAll [ dataPart "slots-line" ]
                    |> Query.count (Expect.equal 0)
        , test "takes in a snapshot that differs only in what is held" <|
            \_ ->
                apply [ loaded five, Page.TabOpened "backlog", loaded (counting [ ( "onHold", 2 ) ]) ] TestPage.fresh
                    |> lineReads "5 of 8 slots taken. Of the beads marked ready, 2 are on hold."
        , describe "is kept by the saved page"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            let
                                before : Page.Model
                                before =
                                    apply [ loaded row.board, Page.TabOpened "backlog" ] TestPage.fresh
                            in
                            case Decode.decodeValue Page.modelDecoder (Page.encodeModel before) of
                                Ok decoded ->
                                    lineReads row.want decoded

                                Err error ->
                                    Expect.fail (Decode.errorToString error)
                )
                [ { name = "with counts, a refusal and a project", board = { five | held = Just (held [ ( "waiting", 1 ), ( "noMarkedSubEpic", 2 ), ( "storyBesideSubEpics", 3 ), ( "emptyEpic", 4 ) ] (Just ( "al-g", "full" )) [ "shop" ]) }, want = "5 of 8 slots taken. Of the beads marked ready, 1 waits for another bead, 2 are epics with no marked sub-epic, 3 are stories beside sub-epics and 4 are epics with nothing open in them. al-g could not be started: full. The beads of shop could not be read." }
                , { name = "after a pass that stopped early", board = { five | held = Just stopped }, want = "5 of 8 slots taken. Docket could not look for work: rex could not list the windows of session docket: no server running" }
                ]
            )
        ]


type alias Board =
    { on : Bool
    , of_ : Int
    , taken : Int
    , held : Maybe Encode.Value
    }


{-| The scheduler on, 5 of 8 slots taken and a pass that found nothing.
-}
five : Board
five =
    { on = True, of_ = 8, taken = 5, held = Just (held [] Nothing []) }


{-| five, whose pass found these counts.
-}
counting : List ( String, Int ) -> Board
counting counts =
    { five | held = Just (held counts Nothing []) }


{-| What a pass found, as docket spells it: the counts, 0 for those not given,
the refused start and the projects it could not read.
-}
held : List ( String, Int ) -> Maybe ( String, String ) -> List String -> Encode.Value
held counts refused unreadable =
    let
        count : String -> ( String, Encode.Value )
        count name =
            ( name
            , counts
                |> List.filter (Tuple.first >> (==) name)
                |> List.map Tuple.second
                |> List.sum
                |> Encode.int
            )
    in
    Encode.object
        (List.map count [ "waiting", "startedBefore", "workedOn", "onHold", "inUnmarkedEpic", "noMarkedSubEpic", "storyBesideSubEpics", "emptyEpic", "startable" ]
            ++ ( "unreadable", Encode.list Encode.string unreadable )
            :: (case refused of
                    Just ( id, why ) ->
                        [ ( "refused", Encode.object [ ( "id", Encode.string id ), ( "why", Encode.string why ) ] ) ]

                    Nothing ->
                        []
               )
        )


stopped : Encode.Value
stopped =
    Encode.object [ ( "failed", Encode.string "rex could not list the windows of session docket: no server running" ) ]


snapshot : Bool -> List ( String, Encode.Value ) -> Snapshot.Snapshot
snapshot on slots =
    Encode.object
        [ ( "seq", Encode.int 1 )
        , ( "sessions", Encode.list identity [] )
        , ( "scheduler", Encode.object [ ( "on", Encode.bool on ), ( "slots", Encode.object slots ) ] )
        ]
        |> Decode.decodeValue Snapshot.decoder
        |> Result.withDefault Fixtures.board


loaded : Board -> Page.Msg
loaded board =
    TestPage.boardLoaded
        (snapshot board.on
            ([ ( "of", Encode.int board.of_ ), ( "cores", Encode.int 16 ), ( "taken", Encode.int board.taken ) ]
                ++ (board.held |> Maybe.map (\found -> [ ( "held", found ) ]) |> Maybe.withDefault [])
            )
        )


loadedWithout : Page.Msg
loadedWithout =
    TestPage.boardLoaded (snapshot True [ ( "of", Encode.int 8 ), ( "cores", Encode.int 16 ) ])


lineReads : String -> Page.Model -> Expectation
lineReads want =
    viewing
        >> Query.find [ dataPiece "scheduler" ]
        >> Query.find [ dataPart "slots-line" ]
        >> Query.has [ Selector.exactText want ]
