module Backlog.BacklogReadTest exposing (suite)

import Backlog.BacklogFixtures exposing (backlogArrives, backlogJson, backlogRead, busyBoard, loaded, markedReady, opened, reportArrives, requested, restoring, without)
import Backlog.BacklogSection as BacklogSection
import Connection.SnapshotReads as SnapshotReads
import Expect
import Fixtures exposing (emptyBacklog, emptyItem, emptyProject)
import Html.Attributes
import Json.Decode as Decode
import Main
import Page.Page as Page
import State.Snapshot.Backlog as Backlog
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, containing, exactText, id)
import TestPage exposing (update, viewing)
import TestQuery exposing (dataPart, dataPiece)
import Trends.TrendsSection as TrendsSection


suite : Test
suite =
    describe "BacklogRead"
        [ reading
        , failures
        , recording
        , savedPages
        ]


reading : Test
reading =
    describe "reading the backlog"
        [ describe "when the page opens"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened row.view row.unsent
                                |> requested Page.Started
                                |> Expect.equal row.want
                )
                [ { name = "the board page asks for the board and the backlog"
                  , view = "board"
                  , unsent = Nothing
                  , want = [ readBoard, readBacklog ]
                  }
                , { name = "the Work page asks for the board and the backlog"
                  , view = "work"
                  , unsent = Nothing
                  , want = [ readBoard, readBacklog ]
                  }
                , { name = "the backlog page asks for the board and the backlog"
                  , view = "backlog"
                  , unsent = Nothing
                  , want = [ readBoard, readBacklog ]
                  }
                , { name = "a page with a stored change sends it first, then reads the board and the backlog"
                  , view = "board"
                  , unsent = Just storedPick
                  , want = [ ( "POST", "/api/threads/c1/answer" ), readBoard, readBacklog ]
                  }
                ]
            )
        , test "the backlog is read every 15 s" <|
            \_ -> Main.backlogInterval |> Expect.within (Expect.Absolute 0) 15000
        , test "by the clock, the board and, each at its own interval, the backlog and Trends are read" <|
            \_ ->
                Main.ticks
                    |> Expect.equal
                        [ ( SnapshotReads.pollInterval, Page.SnapshotReadsMsg SnapshotReads.Tick )
                        , ( Main.backlogInterval, Page.BacklogSectionMsg BacklogSection.BacklogTick )
                        , ( 60000, Page.TrendsSectionMsg TrendsSection.TrendsTick )
                        ]
        , describe "on a tick"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened row.view Nothing
                                |> requested row.msg
                                |> Expect.equal row.want
                )
                [ { name = "the backlog page's board poll goes on"
                  , view = "backlog"
                  , msg = Page.SnapshotReadsMsg SnapshotReads.Tick
                  , want = [ readBoard ]
                  }
                , { name = "the board page reads the backlog on the backlog's tick"
                  , view = "board"
                  , msg = Page.BacklogSectionMsg BacklogSection.BacklogTick
                  , want = [ readBacklog ]
                  }
                , { name = "the Work page reads the backlog on the backlog's tick"
                  , view = "work"
                  , msg = Page.BacklogSectionMsg BacklogSection.BacklogTick
                  , want = [ readBacklog ]
                  }
                , { name = "the backlog page reads the backlog on the backlog's tick"
                  , view = "backlog"
                  , msg = Page.BacklogSectionMsg BacklogSection.BacklogTick
                  , want = [ readBacklog ]
                  }
                ]
            )
        , test "a page loading a report reads nothing on the backlog's tick" <|
            \_ ->
                restoring
                    |> requested (Page.BacklogSectionMsg BacklogSection.BacklogTick)
                    |> Expect.equal []
        ]


failures : Test
failures =
    describe "a project whose beads could not be read"
        [ test "before the first answer no section is drawn and nothing says there are no beads" <|
            \_ ->
                opened "backlog" Nothing
                    |> viewing
                    |> Expect.all
                        [ Query.hasNot [ dataPiece "backlog-project" ]
                        , Query.hasNot [ containing [ exactText "No unclosed beads" ] ]
                        ]
        , test "a failed list shows its sentence alone on its project, beside another that lists its beads" <|
            \_ ->
                opened "backlog" Nothing
                    |> update (backlogRead (twoProjects listedAlpha failedBeta))
                    |> viewing
                    |> Query.findAll [ dataPiece "backlog-project" ]
                    |> Expect.all
                        [ Query.index 0
                            >> Expect.all
                                [ Query.findAll [ dataPart "bead" ] >> Query.count (Expect.equal 1)
                                , Query.findAll [ dataPart "failure" ] >> Query.count (Expect.equal 0)
                                ]
                        , Query.index 1
                            >> Expect.all
                                [ Query.has [ attribute (Html.Attributes.attribute "data-state" "failed") ]
                                , Query.find [ dataPart "name" ] >> Query.has [ exactText "beta" ]
                                , Query.find [ dataPart "failure" ] >> Query.has [ exactText "bd could not list the beads: Error: database is locked" ]
                                , Query.findAll [ dataPart "group" ] >> Query.count (Expect.equal 0)
                                , Query.hasNot [ containing [ exactText "No unclosed beads" ] ]
                                ]
                        ]
        , test "a failed ready shows its sentence on its project and still lists the beads, none marked ready" <|
            \_ ->
                opened "backlog" Nothing
                    |> update (backlogRead (twoProjects unreadyAlpha emptyBeta))
                    |> viewing
                    |> Query.findAll [ dataPiece "backlog-project" ]
                    |> Query.index 0
                    |> Expect.all
                        [ Query.find [ dataPart "failure" ] >> Query.has [ exactText "bd could not tell which beads are ready: Error: database is locked" ]
                        , Query.findAll [ dataPart "bead" ] >> Query.count (Expect.equal 1)
                        , markedReady 0
                        ]
        , test "a failed ready on a project with no beads still shows its sentence" <|
            \_ ->
                opened "backlog" Nothing
                    |> update
                        (Page.BacklogSectionMsg
                            (BacklogSection.BacklogLoaded
                                (Ok
                                    { emptyBacklog | projects = [ { emptyProject | readyError = Just "bd could not tell which beads are ready: Error: database is locked" } ] }
                                )
                            )
                        )
                    |> viewing
                    |> Query.find [ dataPart "failure" ]
                    |> Query.has [ exactText "bd could not tell which beads are ready: Error: database is locked" ]
        , test "a list failing after it listed a bead shows the sentence in its place, until a read lists it again" <|
            \_ ->
                let
                    failed : Page.Model
                    failed =
                        opened "backlog" Nothing
                            |> update (backlogRead (twoProjects listedAlpha emptyBeta))
                            |> update (backlogRead (twoProjects failedAlpha emptyBeta))
                in
                failed
                    |> Expect.all
                        [ viewing
                            >> Expect.all
                                [ Query.findAll [ dataPart "failure" ] >> Query.count (Expect.equal 1)
                                , Query.findAll [ dataPart "bead" ] >> Query.count (Expect.equal 0)
                                ]
                        , update (backlogRead (twoProjects listedAlpha emptyBeta))
                            >> viewing
                            >> Expect.all
                                [ Query.findAll [ dataPart "failure" ] >> Query.count (Expect.equal 0)
                                , Query.findAll [ dataPart "bead" ] >> Query.count (Expect.equal 1)
                                ]
                        ]
        ]


recording : Test
recording =
    describe "a backlog read in the message history"
        (test "the first answer is recorded when it lists no project"
            (\_ ->
                opened "backlog" Nothing
                    |> update noProjects
                    |> Page.messages
                    |> Expect.equal [ "BacklogLoaded" ]
            )
            :: List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            loaded
                                |> update row.msg
                                |> Page.messages
                                |> Expect.equal row.want
                )
                [ { name = "a read that changes a bead is recorded after the first read"
                  , msg = changedRead
                  , want = [ "BacklogLoaded", "BacklogLoaded" ]
                  }
                , { name = "a read of the backlog already shown is left out"
                  , msg = backlogArrives
                  , want = [ "BacklogLoaded" ]
                  }
                , { name = "a failed read is left out"
                  , msg = Page.BacklogSectionMsg (BacklogSection.BacklogLoaded (Err "Cannot reach the server"))
                  , want = [ "BacklogLoaded" ]
                  }
                ]
        )


savedPages : Test
savedPages =
    describe "the backlog page in a report"
        [ test "an encoded backlog decodes to the same backlog, every field of its projects, beads and report beads kept" <|
            \_ ->
                let
                    backlog : Backlog.Backlog
                    backlog =
                        { emptyBacklog
                            | seq = 4
                            , workspace = "~/workspace"
                            , projects =
                                [ { emptyProject
                                    | startAs = Just "alpha-start"
                                    , beads = [ { emptyItem | parent = Just "al-9", labels = [ "ui" ], ready = True } ]
                                    , error = Just "bd could not list the beads"
                                    , readyError = Just "bd did not answer in time"
                                  }
                                ]
                            , reportBeads = [ { id = "dk-7", title = "Keep a log", status = "in_progress", error = "docket does not know its project" } ]
                        }
                in
                Backlog.encode backlog
                    |> Decode.decodeValue Backlog.decoder
                    |> Expect.equal (Ok backlog)
        , test "a restored saved page shows the backlog it held, and sets off no request" <|
            \_ ->
                let
                    arrival : Page.Msg
                    arrival =
                        reportArrives loaded
                in
                restoring
                    |> Expect.all
                        [ requested arrival >> Expect.equal []
                        , update arrival
                            >> viewing
                            >> Expect.all
                                [ Query.findAll [ dataPart "bead" ] >> Query.count (Expect.equal 2)
                                , Query.hasNot [ dataPiece "lanes" ]
                                ]
                        ]
        , test "a saved page without the backlog fields is the board page" <|
            \_ ->
                opened "board" Nothing
                    |> update (TestPage.boardLoaded busyBoard)
                    |> Page.encodeModel
                    |> without [ "screen", "backlog" ]
                    |> Decode.decodeValue Page.modelDecoder
                    |> Result.map
                        (viewing
                            >> Expect.all
                                [ Query.has [ id "card-c1" ]
                                , Query.hasNot [ dataPiece "backlog-project" ]
                                ]
                        )
                    |> Result.withDefault (Expect.fail "the saved page did not decode")
        ]


noProjects : Page.Msg
noProjects =
    Page.BacklogSectionMsg (BacklogSection.BacklogLoaded (Ok emptyBacklog))


changedRead : Page.Msg
changedRead =
    backlogRead (String.replace "\"open\"" "\"blocked\"" backlogJson)


twoProjects : String -> String -> String
twoProjects alpha beta =
    "{\"projects\":[" ++ alpha ++ "," ++ beta ++ "]}"


listedAlpha : String
listedAlpha =
    """{"project":"/w/alpha","name":"alpha","beads":[{"id":"al-1","title":"Fix the login","status":"open","priority":1,"type":"task","labels":[],"ready":false}]}"""


failedAlpha : String
failedAlpha =
    """{"project":"/w/alpha","name":"alpha","beads":[],"error":"bd could not list the beads: Error: database is locked"}"""


unreadyAlpha : String
unreadyAlpha =
    """{"project":"/w/alpha","name":"alpha","beads":[{"id":"al-1","title":"Fix the login","status":"open","priority":1,"type":"task","labels":["ready:dispatch"],"ready":false}],"readyError":"bd could not tell which beads are ready: Error: database is locked"}"""


emptyBeta : String
emptyBeta =
    """{"project":"/w/beta","name":"beta","beads":[]}"""


failedBeta : String
failedBeta =
    """{"project":"/w/beta","name":"beta","beads":[],"error":"bd could not list the beads: Error: database is locked"}"""


storedPick : String
storedPick =
    """[{"id":"page-0:1","card":"c1","action":{"type":"pick","answer":"8080"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"8080"}}]"""


readBoard : ( String, String )
readBoard =
    ( "GET", "/api/snapshot" )


readBacklog : ( String, String )
readBacklog =
    ( "GET", "/api/backlog" )
