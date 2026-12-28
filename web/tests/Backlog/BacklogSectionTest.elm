module Backlog.BacklogSectionTest exposing (suite)

import Backlog.BacklogSection as BacklogSection
import Connection.Effect as Effect
import Connection.Requests as Requests
import Expect
import Fixtures exposing (emptyBacklog)
import Main
import Page.Page as Page
import State.Changes.UnsentPriorities as UnsentPriorities
import Test exposing (Test, describe, test)
import TestPage exposing (flags, update)


suite : Test
suite =
    describe "the backlog tab"
        [ test "the backlog's tick asks for the backlog to be read and leaves the tab as it was" <|
            \_ ->
                tick context
                    |> Expect.equal ( BacklogSection.initial, [ Requests.backlogRequest "page-1" ] )
        , test "the backlog's tick while a report is restored asks for nothing and leaves the tab as it was" <|
            \_ ->
                tick { context | restoring = True }
                    |> Expect.equal ( BacklogSection.initial, [] )
        , describe "a backlog read in the message history"
            [ test "a tick of the backlog's timer is left out" <|
                \_ ->
                    loaded
                        |> update (Page.BacklogSectionMsg BacklogSection.BacklogTick)
                        |> Page.messages
                        |> Expect.equal [ "BacklogLoaded" ]
            ]
        ]


context : BacklogSection.Context
context =
    { page = "page-1", restoring = False, priorities = UnsentPriorities.empty }


{-| A new section after its timer's tick, and what it asks docket for.
-}
tick : BacklogSection.Context -> ( BacklogSection.State, List Requests.Request )
tick given =
    let
        ( state, effects ) =
            BacklogSection.update given BacklogSection.BacklogTick BacklogSection.initial
    in
    ( state, Effect.requests effects )


{-| The backlog page after its first read, which lists no project.
-}
loaded : Page.Model
loaded =
    Main.init { flags | view = "backlog" }
        |> Tuple.first
        |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLoaded (Ok emptyBacklog)))
