module BacklogTest exposing (suite)

import Backlog
import Board
import Expect
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, containing, exactText, id, tag)
import Time


suite : Test
suite =
    describe "the backlog page"
        [ reading
        , drawing
        , recording
        , beside
        , snapshots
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
                                |> requested Main.Started
                                |> Expect.equal row.want
                )
                [ { name = "the board page asks for the board and not the backlog"
                  , view = "board"
                  , unsent = Nothing
                  , want = [ readBoard ]
                  }
                , { name = "the backlog page asks for the board and the backlog"
                  , view = "backlog"
                  , unsent = Nothing
                  , want = [ readBoard, readBacklog ]
                  }
                , { name = "the backlog page sends the stored unsent changes again, as the board page does"
                  , view = "backlog"
                  , unsent = Just storedPick
                  , want = [ ( "POST", "/api/cards/c1/answer" ), readBoard, readBacklog ]
                  }
                ]
            )
        , test "the backlog is read every 15 s" <|
            \_ -> Main.backlogInterval |> Expect.within (Expect.Absolute 0) 15000
        , describe "by the clock"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened row.view Nothing
                                |> Main.ticksFor
                                |> List.map (\( interval, tick ) -> ( interval, tick (Time.millisToPosix 0) ))
                                |> Expect.equal row.want
                )
                [ { name = "the backlog page reads the board and, at its own interval, the backlog"
                  , view = "backlog"
                  , want =
                        [ ( Main.pollInterval, Main.Tick (Time.millisToPosix 0) )
                        , ( Main.backlogInterval, Main.BacklogTick (Time.millisToPosix 0) )
                        ]
                  }
                , { name = "the board page reads only the board"
                  , view = "board"
                  , want = [ ( Main.pollInterval, Main.Tick (Time.millisToPosix 0) ) ]
                  }
                ]
            )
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
                  , msg = Main.Tick (Time.millisToPosix 0)
                  , want = [ readBoard ]
                  }
                , { name = "the backlog page reads the backlog on the backlog's tick"
                  , view = "backlog"
                  , msg = Main.BacklogTick (Time.millisToPosix 0)
                  , want = [ readBacklog ]
                  }
                , { name = "the board page never reads the backlog"
                  , view = "board"
                  , msg = Main.BacklogTick (Time.millisToPosix 0)
                  , want = []
                  }
                ]
            )
        ]


drawing : Test
drawing =
    describe "a loaded backlog"
        [ test "each project has a section headed by its name, in the order given" <|
            \_ ->
                viewing loaded
                    |> Query.findAll [ tag "section", piece "backlog-project" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.find [ part "name" ] >> Query.has [ exactText "alpha" ]
                        , Query.index 1 >> Query.find [ part "name" ] >> Query.has [ exactText "beta" ]
                        ]
        , test "a bead's row shows its id, title, status and priority, and the rows keep the server's order" <|
            \_ ->
                viewing loaded
                    |> Query.findAll [ part "bead" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> rowReads "al-2" "Pick a font" "in_progress" "P2"
                        , Query.index 1 >> rowReads "al-1" "Fix the login" "open" "P1"
                        ]
        , test "a project with no beads says so" <|
            \_ ->
                viewing loaded
                    |> Query.findAll [ piece "backlog-project" ]
                    |> Expect.all
                        [ Query.index 1 >> Query.has [ containing [ exactText "No unclosed beads" ] ]
                        , Query.index 0 >> Query.hasNot [ containing [ exactText "No unclosed beads" ] ]
                        ]
        , test "pressing a bead's id opens the bead with its project" <|
            \_ ->
                viewing loaded
                    |> Query.find [ tag "a", part "bead-link", containing [ exactText "al-1" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.BeadOpened "al-1" "/w/alpha")
        , test "a failed read keeps the backlog last shown" <|
            \_ ->
                loaded
                    |> update (Main.BacklogLoaded (Err "Cannot reach the server"))
                    |> viewing
                    |> Query.findAll [ part "bead" ]
                    |> Query.count (Expect.equal 2)
        , test "a later read holding a new bead draws it" <|
            \_ ->
                loaded
                    |> update grownRead
                    |> viewing
                    |> Query.findAll [ part "bead" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 3)
                        , Query.index 2 >> rowReads "al-3" "Ship it" "open" "P3"
                        ]
        , test "an opened bead is drawn in the bead panel over the backlog" <|
            \_ ->
                loaded
                    |> update (Main.BeadOpened "al-1" "/w/alpha")
                    |> viewing
                    |> Expect.all
                        [ Query.find [ piece "bead-panel" ] >> Query.find [ part "id" ] >> Query.has [ exactText "al-1" ]
                        , Query.findAll [ part "bead" ] >> Query.count (Expect.equal 2)
                        ]
        ]


recording : Test
recording =
    describe "a backlog read in the message history"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        loaded
                            |> update row.msg
                            |> Main.messages
                            |> Expect.equal row.want
            )
            [ { name = "a read that changes a bead is recorded after the first read"
              , msg = changedRead
              , want = [ backlogArrives, changedRead ]
              }
            , { name = "a read of the backlog already shown is left out"
              , msg = backlogArrives
              , want = [ backlogArrives ]
              }
            , { name = "a failed read is left out"
              , msg = Main.BacklogLoaded (Err "Cannot reach the server")
              , want = [ backlogArrives ]
              }
            ]
        )


beside : Test
beside =
    describe "the rest of the page"
        [ test "the backlog page draws no asks and no work tree, and keeps the report button" <|
            \_ ->
                loaded
                    |> update (Main.BoardLoaded Nothing (Ok busyBoard))
                    |> viewing
                    |> Expect.all
                        [ Query.hasNot [ piece "lanes" ]
                        , Query.hasNot [ id "card-c1" ]
                        , Query.hasNot [ piece "work" ]
                        , Query.has [ id "report-button" ]
                        ]
        , test "the board page draws the asks, no work tree and no backlog" <|
            \_ ->
                opened "board" Nothing
                    |> update (Main.BoardLoaded Nothing (Ok busyBoard))
                    |> viewing
                    |> Expect.all
                        [ Query.has [ id "card-c1" ]
                        , Query.hasNot [ piece "work" ]
                        , Query.hasNot [ piece "backlog-project" ]
                        ]
        , test "on the backlog page a card key answers no hidden card" <|
            \_ ->
                loaded
                    |> update (Main.BoardLoaded Nothing (Ok busyBoard))
                    |> update (Main.CardFocused "c1")
                    |> (\m -> Decode.decodeValue (Main.cardKeyDecoder m) keyA)
                    |> Expect.err
        ]


snapshots : Test
snapshots =
    describe "the backlog page in a report"
        [ test "a restored snapshot shows the backlog it held, and sets off no request" <|
            \_ ->
                let
                    arrival : Main.Msg
                    arrival =
                        reportArrives [] loaded
                in
                restoring
                    |> Expect.all
                        [ requested arrival >> Expect.equal []
                        , update arrival
                            >> viewing
                            >> Expect.all
                                [ Query.findAll [ part "bead" ] >> Query.count (Expect.equal 2)
                                , Query.hasNot [ piece "lanes" ]
                                ]
                        ]
        , test "after 20 board loads the history is cut to the last 10, and a report filed then still restores the backlog" <|
            \_ ->
                let
                    polled : Main.Model
                    polled =
                        List.foldl update loaded (List.map boardLoad (List.range 1 20))
                in
                polled
                    |> Expect.all
                        [ Main.messages >> Expect.equal (List.map boardLoad (List.range 11 20))
                        , \page ->
                            restoring
                                |> update (reportArrives (Main.messages page) page)
                                |> viewing
                                |> Query.findAll [ part "bead" ]
                                |> Query.count (Expect.equal 2)
                        ]
        , test "a snapshot saved without the backlog fields is the board page" <|
            \_ ->
                opened "board" Nothing
                    |> update (Main.BoardLoaded Nothing (Ok busyBoard))
                    |> Main.encodeModel
                    |> without [ "screen", "backlog" ]
                    |> Decode.decodeValue Main.modelDecoder
                    |> Result.map
                        (viewing
                            >> Expect.all
                                [ Query.has [ id "card-c1" ]
                                , Query.hasNot [ piece "backlog-project" ]
                                ]
                        )
                    |> Result.withDefault (Expect.fail "the snapshot did not decode")
        ]


opened : String -> Maybe String -> Main.Model
opened view unsent =
    Main.init { page = "page-1", pageBuild = "build-1", report = Nothing, view = view, unsent = unsent, touch = False } |> Tuple.first


loaded : Main.Model
loaded =
    update backlogArrives (opened "backlog" Nothing)


{-| A page loading the report r1.
-}
restoring : Main.Model
restoring =
    Main.init { page = "page-2", pageBuild = "build-1", report = Just "r1", view = "board", unsent = Nothing, touch = False } |> Tuple.first


{-| The arrival of a report with these messages, filed from this page.
-}
reportArrives : List Main.Msg -> Main.Model -> Main.Msg
reportArrives messages filed =
    Main.ReportLoaded
        (Ok
            { messages = messages
            , scroll = { x = 0, y = 0 }
            , model = Decode.decodeValue Main.modelDecoder (Main.encodeModel filed) |> Result.toMaybe
            }
        )


boardLoad : Int -> Main.Msg
boardLoad n =
    Main.BoardLoaded (Just ("B" ++ String.fromInt n)) (Ok Fixtures.board)


backlogArrives : Main.Msg
backlogArrives =
    backlogRead backlogJson


changedRead : Main.Msg
changedRead =
    backlogRead (String.replace "\"open\"" "\"blocked\"" backlogJson)


grownRead : Main.Msg
grownRead =
    backlogRead
        (String.replace "\"ready\":false}\n        ]}"
            "\"ready\":false},{\"id\":\"al-3\",\"title\":\"Ship it\",\"status\":\"open\",\"priority\":3,\"type\":\"task\",\"labels\":[],\"ready\":false}\n        ]}"
            backlogJson
        )


backlogRead : String -> Main.Msg
backlogRead json =
    Main.BacklogLoaded (Decode.decodeString Backlog.decoder json |> Result.mapError Decode.errorToString)


backlogJson : String
backlogJson =
    """{"projects":[
        {"project":"/w/alpha","name":"alpha","beads":[
            {"id":"al-2","title":"Pick a font","status":"in_progress","priority":2,"type":"task","labels":[],"ready":false},
            {"id":"al-1","title":"Fix the login","status":"open","priority":1,"type":"task","parent":"al-9","labels":["ui"],"ready":false}
        ]},
        {"project":"/w/beta","name":"beta","beads":[]}
    ]}"""


busyBoard : Board.Board
busyBoard =
    let
        base : Board.Board
        base =
            Fixtures.board
    in
    { base
        | units =
            [ { unit = "dk-1"
              , project = "docket"
              , title = "A title"
              , standing = "working"
              , step = "a step"
              , waitingOn = ""
              , until = ""
              , why = "a why"
              , stopped = False
              , branch = ""
              , land = ""
              , leftovers = []
              , session = "s1"
              , sessionName = ""
              }
            ]
    }


storedPick : String
storedPick =
    """[{"id":"page-0:1","card":"c1","action":{"type":"pick","answer":"8080"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"8080"}}]"""


readBoard : ( String, String )
readBoard =
    ( "GET", "/api/board" )


readBacklog : ( String, String )
readBacklog =
    ( "GET", "/api/backlog" )


requested : Main.Msg -> Main.Model -> List ( String, String )
requested msg m =
    Main.requestsFor m msg |> List.map (\r -> ( r.method, r.url ))


update : Main.Msg -> Main.Model -> Main.Model
update msg m =
    Main.update msg m |> Tuple.first


viewing : Main.Model -> Query.Single Main.Msg
viewing m =
    Main.view m |> Query.fromHtml


rowReads : String -> String -> String -> String -> Query.Single msg -> Expect.Expectation
rowReads bead title status priority =
    Expect.all
        [ Query.find [ part "id" ] >> Query.has [ exactText bead ]
        , Query.find [ part "title" ] >> Query.has [ exactText title ]
        , Query.find [ part "status" ] >> Query.has [ exactText status ]
        , Query.find [ part "priority" ] >> Query.has [ exactText priority ]
        ]


keyA : Encode.Value
keyA =
    Encode.object
        [ ( "key", Encode.string "a" )
        , ( "ctrlKey", Encode.bool False )
        , ( "altKey", Encode.bool False )
        , ( "metaKey", Encode.bool False )
        , ( "shiftKey", Encode.bool False )
        , ( "repeat", Encode.bool False )
        , ( "target", Encode.object [ ( "tagName", Encode.string "BODY" ), ( "isContentEditable", Encode.bool False ) ] )
        ]


without : List String -> Encode.Value -> Encode.Value
without names value =
    Decode.decodeValue (Decode.keyValuePairs Decode.value) value
        |> Result.withDefault []
        |> List.filter (\( name, _ ) -> not (List.member name names))
        |> Encode.object


piece : String -> Selector
piece name =
    attribute (Html.Attributes.attribute "data-piece" name)


part : String -> Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)
