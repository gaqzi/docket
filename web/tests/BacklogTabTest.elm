module BacklogTabTest exposing (suite)

import Api
import BacklogTab
import Effect
import Expect
import Fixtures exposing (emptyBacklog)
import Main
import Priorities
import Test exposing (Test, describe, test)


suite : Test
suite =
    describe "the backlog tab"
        [ test "the backlog's tick asks for the backlog to be read and leaves the tab as it was" <|
            \_ ->
                tick context
                    |> Expect.equal ( BacklogTab.initial, [ Api.backlogRequest "page-1" ] )
        , test "the backlog's tick while a report is restored asks for nothing and leaves the tab as it was" <|
            \_ ->
                tick { context | restoring = True }
                    |> Expect.equal ( BacklogTab.initial, [] )
        , describe "a backlog read in the message history"
            [ test "a tick of the backlog's timer is left out" <|
                \_ ->
                    loaded
                        |> update (Main.BacklogTabMsg BacklogTab.BacklogTick)
                        |> Main.messages
                        |> Expect.equal [ "BacklogLoaded" ]
            ]
        ]


context : BacklogTab.Context
context =
    { page = "page-1", restoring = False, priorities = Priorities.empty }


{-| The new tab after its timer's tick, and what it asks docket for.
-}
tick : BacklogTab.Context -> ( BacklogTab.State, List Api.Request )
tick given =
    let
        ( state, effects, _ ) =
            BacklogTab.update given BacklogTab.BacklogTick BacklogTab.initial
    in
    ( state, Effect.requests effects )


{-| The backlog page after its first read, which lists no project.
-}
loaded : Main.Model
loaded =
    Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "backlog", unsent = Nothing, touch = False, connection = Fixtures.connection }
        |> Tuple.first
        |> update (Main.BacklogTabMsg (BacklogTab.BacklogLoaded (Ok emptyBacklog)))


update : Main.Msg -> Main.Model -> Main.Model
update msg m =
    Main.update msg m |> Tuple.first
