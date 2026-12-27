module BacklogTabTest exposing (suite)

import BacklogTab
import Expect
import Fixtures
import Main
import Priorities
import Test exposing (Test, describe, test)


suite : Test
suite =
    describe "the backlog tab"
        [ test "the backlog's tick asks for the backlog to be read and leaves the tab as it was" <|
            \_ ->
                BacklogTab.update Priorities.empty BacklogTab.BacklogTick BacklogTab.initial
                    |> Expect.equal ( BacklogTab.initial, BacklogTab.ReadBacklog )
        , describe "a backlog read in the message history"
            [ test "a tick of the backlog's timer is left out" <|
                \_ ->
                    loaded
                        |> update (Main.BacklogTabMsg BacklogTab.BacklogTick)
                        |> Main.messages
                        |> Expect.equal [ "BacklogLoaded" ]
            ]
        ]


{-| The backlog page after its first read, which lists no project.
-}
loaded : Main.Model
loaded =
    Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "backlog", unsent = Nothing, touch = False, connection = Fixtures.connection }
        |> Tuple.first
        |> update (Main.BacklogTabMsg (BacklogTab.BacklogLoaded (Ok { seq = 0, reportBeads = [], workspace = "", projects = [] })))


update : Main.Msg -> Main.Model -> Main.Model
update msg m =
    Main.update msg m |> Tuple.first
