module IdleFlagTest exposing (suite)

{-| The flag on the stack of a session that went idle with nothing on the
docket. Docket decides which session is flagged and sends idleSince; the page
draws a stack for it, with the time in the page's zone.
-}

import Api
import Board exposing (Status(..))
import Expect exposing (Expectation)
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector)
import Time


suite : Test
suite =
    describe "the flag of an idle session"
        [ flagged
        , zoned
        , going
        , keys
        , removing
        ]


type alias FlaggedRow =
    { name : String
    , session : Board.Session
    , shows : List ( String, String )
    }


flagged : Test
flagged =
    describe "is on a stack in the session's project lane, with no card drawn"
        (List.map flaggedRow
            [ { name = "for a session docket did not start, with no card"
              , session = idle (Fixtures.session [])
              , shows = [ flag "10:42" ]
              }
            , { name = "for a session whose cards are sent or withdrawn"
              , session = idle (Fixtures.session [ card Sent "c1", card Withdrawn "c2" ])
              , shows = [ flag "10:42" ]
              }
            , { name = "beside the mark of a session that ended"
              , session = ended (idle (Fixtures.session []))
              , shows = [ flag "10:42", ( "session-mark", "ended" ) ]
              }
            , { name = "beside the land note of a session docket started"
              , session = noted "restart failed: rex could not open the tab" (idle (startedByDocket (Fixtures.session [])))
              , shows = [ flag "10:42", ( "landing", "restart failed: rex could not open the tab" ) ]
              }
            ]
        )


flaggedRow : FlaggedRow -> Test
flaggedRow row =
    test row.name <|
        \_ ->
            loaded [ row.session ]
                |> view
                |> Query.find [ dataPiece "board" ]
                |> Expect.all
                    [ Query.find [ dataPart "project" ] >> Query.has [ Selector.exactText "/work/p" ]
                    , Query.find (stackNaming "s1") >> showing row.shows
                    , Query.findAll [ dataPiece "card" ] >> Query.count (Expect.equal 0)
                    ]


showing : List ( String, String ) -> Query.Single Main.Msg -> Expectation
showing parts stack =
    Expect.all
        (List.map
            (\( part, words ) -> Query.find [ dataPart part ] >> Query.has [ Selector.exactText words ])
            parts
        )
        stack


zoned : Test
zoned =
    describe "reads the time in the page's zone, as HH:MM"
        (List.map
            (\( name, ( offset, since ), want ) ->
                test name <|
                    \_ ->
                        let
                            base : Board.Session
                            base =
                                Fixtures.session []
                        in
                        apply [ Main.ClockRead offset ] (loaded [ { base | idleSince = Just since } ])
                            |> stackOf "s1"
                            |> showing [ flag want ]
            )
            [ ( "a zone ahead of UTC, on the next day there, padded", ( 60, at 23 5 ), "00:05" )
            , ( "a zone behind UTC, on the day before there", ( -300, at 2 7 ), "21:07" )
            ]
        )


type alias GoingRow =
    { name : String
    , before : Board.Session
    , changed : Board.Session
    , stacks : Int
    }


going : Test
going =
    describe "goes with a changes reply that has no idleSince"
        (List.map goingRow
            [ { name = "and takes the stack only the flag held"
              , before = idle (Fixtures.session [])
              , changed = Fixtures.session []
              , stacks = 0
              }
            , { name = "and leaves the stack of a session docket started"
              , before = idle (startedByDocket (Fixtures.session []))
              , changed = startedByDocket (Fixtures.session [])
              , stacks = 1
              }
            , { name = "and leaves the stack that the same reply gives a card"
              , before = idle (Fixtures.session [])
              , changed = Fixtures.session [ card Open "c1" ]
              , stacks = 1
              }
            , { name = "and takes the stack of an ended session docket did not start, its cards all sent"
              , before = idle (Fixtures.session [ card Sent "c1" ])
              , changed = ended (Fixtures.session [ card Sent "c1" ])
              , stacks = 0
              }
            ]
        )


goingRow : GoingRow -> Test
goingRow row =
    test row.name <|
        \_ ->
            let
                before : Main.Model
                before =
                    loaded [ row.before ]
            in
            ( before, apply [ Main.BoardChanged Nothing (boardOf 2 [ row.changed ]) ] before )
                |> Expect.all
                    [ Tuple.first >> view >> Query.findAll [ dataPart "idle" ] >> Query.count (Expect.equal 1)
                    , Tuple.second >> view >> Query.findAll [ dataPart "idle" ] >> Query.count (Expect.equal 0)
                    , Tuple.second >> view >> Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal row.stacks)
                    ]


keys : Test
keys =
    describe "on a stack with no card, between the stacks of c1 and c3"
        (List.map
            (\( name, ( from, key ), want ) ->
                test name <|
                    \_ ->
                        let
                            first : Board.Session
                            first =
                                Fixtures.session [ card Open "c1" ]

                            between : Board.Session
                            between =
                                idle (Fixtures.session [])

                            last : Board.Session
                            last =
                                Fixtures.session [ card Open "c3" ]

                            model : Main.Model
                            model =
                                apply [ Main.CardFocused from ]
                                    (loaded [ first, { between | session = "s2" }, { last | session = "s3" } ])
                        in
                        model
                            |> Expect.all
                                [ stackOf "s2" >> showing [ flag "10:42" ]
                                , Main.cardKeyDecoder
                                    >> (\decoder -> Decode.decodeValue decoder (keyOnBody key))
                                    >> Expect.equal (Ok (Main.CardMoved want))
                                ]
            )
            [ ( "l passes over it", ( "c1", "l" ), "c3" )
            , ( "h passes over it", ( "c3", "h" ), "c1" )
            ]
        )


removing : Test
removing =
    test "Remove on a stack only the flag holds posts a remove naming no card and leaves its line" <|
        \_ ->
            let
                asked : Main.Model
                asked =
                    apply [ Main.RemovePressed "s1" ] (loaded [ idle (Fixtures.session []) ])
            in
            asked
                |> stackOf "s1"
                |> Query.find [ Selector.tag "button", Selector.containing [ Selector.exactText "Yes" ] ]
                |> Event.simulate Event.click
                |> Event.toResult
                |> Result.map
                    (\yes ->
                        ( Main.requestsFor asked yes, apply [ yes ] asked )
                            |> Expect.all
                                [ Tuple.first
                                    >> Fixtures.sameRequests [ Api.removeRequest "page-1" "page-1:1" "s1" [] ]
                                , Tuple.second
                                    >> view
                                    >> Query.find [ dataPart "removed" ]
                                    >> Query.has [ Selector.exactText "Removed s1" ]
                                ]
                    )
                |> Result.withDefault (Expect.fail "the question has no Yes")



-- THE BOARD


{-| The session, idle since 10:42 UTC.
-}
idle : Board.Session -> Board.Session
idle session =
    { session | idleSince = Just (at 10 42) }


ended : Board.Session -> Board.Session
ended session =
    { session | ended = True }


startedByDocket : Board.Session -> Board.Session
startedByDocket session =
    { session | firstPrompt = Just "fix it" }


noted : String -> Board.Session -> Board.Session
noted note session =
    { session | landNote = Just note }


card : Status -> String -> Board.Card
card status cardId =
    let
        base : Board.Card
        base =
            Fixtures.card
    in
    { base | id = cardId, status = status }


{-| That time of 2026-12-25, UTC.
-}
at : Int -> Int -> Time.Posix
at hour minute =
    Time.millisToPosix (1798156800000 + (hour * 60 + minute) * 60000)


boardOf : Int -> List Board.Session -> Board.Board
boardOf seq sessions =
    { notifications = Nothing, undo = Nothing, seq = seq, home = "", prefixes = [], units = [], sessions = sessions }



-- THE PAGE


{-| The page in a zone at UTC, showing these sessions.
-}
loaded : List Board.Session -> Main.Model
loaded sessions =
    apply [ Main.ClockRead 0, Main.BoardLoaded Nothing (Ok (boardOf 1 sessions)) ] Fixtures.fresh


apply : List Main.Msg -> Main.Model -> Main.Model
apply msgs model =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) model msgs


view : Main.Model -> Query.Single Main.Msg
view =
    Main.view >> Query.fromHtml


stackNaming : String -> List Selector
stackNaming session =
    [ dataPiece "stack", Selector.containing [ dataPart "session", Selector.exactText session ] ]


stackOf : String -> Main.Model -> Query.Single Main.Msg
stackOf session =
    view >> Query.find (stackNaming session)


flag : String -> ( String, String )
flag time =
    ( "idle", "idle since " ++ time )


keyOnBody : String -> Encode.Value
keyOnBody key =
    Encode.object
        [ ( "key", Encode.string key )
        , ( "target", Encode.object [ ( "tagName", Encode.string "BODY" ), ( "isContentEditable", Encode.bool False ) ] )
        ]


dataPiece : String -> Selector
dataPiece name =
    Selector.attribute (Html.Attributes.attribute "data-piece" name)


dataPart : String -> Selector
dataPart name =
    Selector.attribute (Html.Attributes.attribute "data-part" name)
