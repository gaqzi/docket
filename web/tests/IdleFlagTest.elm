module IdleFlagTest exposing (suite)

{-| The flag of a session that went idle with nothing on the docket, on its Work
line. Docket decides which session is flagged and sends idleSince; the page reads
the time in the page's zone.
-}

import Board exposing (Status(..))
import Expect exposing (Expectation)
import Fixtures
import Html.Attributes
import Main
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector)
import Time


suite : Test
suite =
    describe "the flag of an idle session"
        [ flagged
        , zoned
        ]


flagged : Test
flagged =
    describe "is on the session's Work line, though it has no thread"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        loaded [ row.session ]
                            |> statusReads "idle since 10:42"
            )
            [ { name = "when its threads are sent or withdrawn", session = idle (Fixtures.session [ card Sent "c1", card Withdrawn "c2" ]) }
            , { name = "when it ended", session = ended (idle (Fixtures.session [])) }
            ]
        )


{-| Days are counted from 25 December 2026. An offset is what the page reads of
its clock, so a zone behind UTC may read as most of a day ahead, and one ahead
as most of a day behind.
-}
zoned : Test
zoned =
    describe "reads the time in the page's zone, with the day when that is not the day of the last reply"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        let
                            base : Board.Session
                            base =
                                Fixtures.session []
                        in
                        apply
                            (Main.ClockRead row.offset
                                :: Main.BoardLoaded Nothing (Ok (boardOf 1 [ { base | idleSince = Just row.since } ]))
                                :: (row.replied |> Maybe.map (Main.ReplyTimed >> List.singleton) |> Maybe.withDefault [])
                                ++ [ Main.TabOpened "work" ]
                            )
                            Fixtures.fresh
                            |> statusReads row.want
            )
            [ { name = "the same day, from its first minute to its last", offset = 0, since = at 0 0, replied = Just (at 23 59), want = "idle since 00:00" }
            , { name = "the day before, a minute ago", offset = 0, since = on -1 23 59, replied = Just (at 0 0), want = "idle since yesterday 23:59" }
            , { name = "the day before, nearly two days ago", offset = 0, since = on -1 0 0, replied = Just (at 23 59), want = "idle since yesterday 00:00" }
            , { name = "two days back", offset = 0, since = on -2 23 59, replied = Just (at 0 0), want = "idle since 23 Dec 23:59" }
            , { name = "a day of one digit", offset = 0, since = on -22 9 5, replied = Just (at 19 44), want = "idle since 3 Dec 09:05" }
            , { name = "the day before across the new year", offset = 0, since = on 6 21 17, replied = Just (on 7 19 44), want = "idle since yesterday 21:17" }
            , { name = "the same date a year before", offset = 0, since = on -365 10 42, replied = Just (at 19 44), want = "idle since 25 Dec 10:42" }
            , { name = "a zone ahead of UTC, where both times are on the 25th", offset = 120, since = on -1 23 30, replied = Just (at 8 0), want = "idle since 01:30" }
            , { name = "a zone ahead of UTC read as behind, two days back there", offset = -1320, since = on -3 23 30, replied = Just (at 8 0), want = "idle since 23 Dec 01:30" }
            , { name = "a zone behind UTC, where the idle time is the day before", offset = -300, since = at 2 0, replied = Just (at 15 0), want = "idle since yesterday 21:00" }
            , { name = "a zone behind UTC read as ahead, three days back there", offset = 1140, since = on -2 2 0, replied = Just (at 15 0), want = "idle since 22 Dec 21:00" }
            , { name = "a zone ahead of UTC, on the next day there, padded", offset = 60, since = at 23 5, replied = Just (at 23 30), want = "idle since 00:05" }
            , { name = "with the date until a reply is timed, on the same day", offset = 0, since = at 10 42, replied = Nothing, want = "idle since 25 Dec 10:42" }
            ]
        )



-- THE BOARD


{-| The session, idle since 10:42 UTC.
-}
idle : Board.Session -> Board.Session
idle session =
    { session | idleSince = Just (at 10 42) }


ended : Board.Session -> Board.Session
ended session =
    { session | ended = True }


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
at =
    on 0


{-| That time, UTC, so many days after 2026-12-25.
-}
on : Int -> Int -> Int -> Time.Posix
on day hour minute =
    Time.millisToPosix (1798156800000 + ((day * 24 + hour) * 60 + minute) * 60000)


boardOf : Int -> List Board.Session -> Board.Board
boardOf seq sessions =
    { notifications = Nothing, schedulerOn = False, undo = Nothing, seq = seq, home = "", running = [], prefixes = [], units = [], sessions = sessions }



-- THE PAGE


{-| The Work tab of the page in a zone at UTC, showing these sessions, last
replied to at 19:44 on 25 December.
-}
loaded : List Board.Session -> Main.Model
loaded sessions =
    apply [ Main.ClockRead 0, Main.BoardLoaded Nothing (Ok (boardOf 1 sessions)), Main.ReplyTimed (at 19 44), Main.TabOpened "work" ] Fixtures.fresh


apply : List Main.Msg -> Main.Model -> Main.Model
apply msgs model =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) model msgs


view : Main.Model -> Query.Single Main.Msg
view =
    Main.view >> Query.fromHtml


statusReads : String -> Main.Model -> Expectation
statusReads words =
    view >> Query.find [ dataPiece "work-session" ] >> Query.find [ dataPart "status" ] >> Query.has [ Selector.exactText words ]


dataPiece : String -> Selector
dataPiece name =
    Selector.attribute (Html.Attributes.attribute "data-piece" name)


dataPart : String -> Selector
dataPart name =
    Selector.attribute (Html.Attributes.attribute "data-part" name)
