module Connection.Connection exposing (State, clockRead, decoder, encode, failure, initial, line, outcome, repliedAt, replyTimed, success, timeAhead, timeOrDate, timeOrWeekday, timeSince, zoneOffset)

{-| Whether the snapshot polls get through, and what the page says when they do
not. Every function here is pure.
-}

import Connection.ConnectionRecord as ConnectionRecord
import Http
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Time


{-| offset is the page's zone in minutes ahead of UTC, repliedAt the time the
latest timed reply to a poll arrived and failures the polls failed in a row.
-}
type State
    = State
        { offset : Int
        , repliedAt : Maybe Time.Posix
        , failures : Int
        }


initial : State
initial =
    State { offset = 0, repliedAt = Nothing, failures = 0 }


{-| How many minutes the zone's clock is ahead of UTC at that time, counted
round the clock, so that a zone behind UTC may read as most of a day ahead.
-}
zoneOffset : Time.Zone -> Time.Posix -> Int
zoneOffset zone time =
    minuteOfDay zone time - minuteOfDay Time.utc time


minuteOfDay : Time.Zone -> Time.Posix -> Int
minuteOfDay zone time =
    Time.toHour zone time * 60 + Time.toMinute zone time


clockRead : Int -> State -> State
clockRead offset (State state) =
    State { state | offset = offset }


{-| Counts a poll that succeeded; replyTimed says when its reply arrived.
-}
success : State -> State
success (State state) =
    State { state | failures = 0 }


replyTimed : Time.Posix -> State -> State
replyTimed time (State state) =
    State { state | repliedAt = Just time }


{-| When the latest timed reply arrived; Nothing until one is timed.
-}
repliedAt : State -> Maybe Time.Posix
repliedAt (State state) =
    state.repliedAt


{-| How a poll that did not reach docket failed: a network error, a timeout or a
5xx. Nothing for any other error.
-}
outcome : Http.Error -> Maybe ConnectionRecord.Outcome
outcome error =
    case error of
        Http.NetworkError ->
            Just ConnectionRecord.NetworkError

        Http.Timeout ->
            Just ConnectionRecord.Timeout

        Http.BadStatus status ->
            if status >= 500 then
                Just ConnectionRecord.ServerError

            else
                Nothing

        Http.BadUrl _ ->
            Nothing

        Http.BadBody _ ->
            Nothing


{-| Counts a poll that did not reach docket (see outcome). Any other error leaves the count as it was.
-}
failure : Http.Error -> State -> State
failure error (State state) =
    if outcome error == Nothing then
        State state

    else
        State { state | failures = state.failures + 1 }


{-| The sentence saying that the snapshot may be old; Nothing until 2 polls in a
row have failed.
-}
line : State -> Maybe String
line (State state) =
    if state.failures < 2 then
        Nothing

    else
        let
            since : String
            since =
                state.repliedAt
                    |> Maybe.map (\time -> " since " ++ timeOfDay (State state) time)
                    |> Maybe.withDefault ""
        in
        Just ("No connection" ++ since ++ ": the board may be out of date.")


{-| HH:MM in the page's zone.
-}
timeOfDay : State -> Time.Posix -> String
timeOfDay (State state) time =
    let
        local : Time.Posix
        local =
            Time.millisToPosix (Time.posixToMillis time + state.offset * 60000)

        twoDigits : Int -> String
        twoDigits n =
            String.padLeft 2 '0' (String.fromInt n)
    in
    twoDigits (Time.toHour Time.utc local) ++ ":" ++ twoDigits (Time.toMinute Time.utc local)


{-| A past time in the page's zone: HH:MM on the day of the last timed reply,
"yesterday HH:MM" on the day before, else "D Mon HH:MM", which is also the form
until a reply is timed.
-}
timeSince : State -> Time.Posix -> String
timeSince (State state) time =
    case Maybe.map (\now -> dayOf (State state) now - dayOf (State state) time) state.repliedAt of
        Just 0 ->
            timeOfDay (State state) time

        Just 1 ->
            "yesterday " ++ timeOfDay (State state) time

        _ ->
            dateAndTime (State state) time


{-| HH:MM in the page's zone for a time on the day of the last timed reply,
else "D Mon HH:MM", which is also the form until a reply is timed.
-}
timeOrDate : State -> Time.Posix -> String
timeOrDate (State state) time =
    if Maybe.map (dayOf (State state)) state.repliedAt == Just (dayOf (State state) time) then
        timeOfDay (State state) time

    else
        dateAndTime (State state) time


{-| HH:MM in the page's zone for a time on the day of the last timed reply,
else "Mon 21 Dec HH:MM", which is also the form until a reply is timed.
-}
timeOrWeekday : State -> Time.Posix -> String
timeOrWeekday state time =
    let
        short : String
        short =
            timeOrDate state time
    in
    if short == timeOfDay state time then
        short

    else
        weekdayName (Time.toWeekday Time.utc (inZone state time)) ++ " " ++ short


{-| A coming time in the page's zone: HH:MM on the day of the last timed reply,
"tomorrow HH:MM" on the day after, else "D Mon HH:MM", which is also the form
until a reply is timed.
-}
timeAhead : State -> Time.Posix -> String
timeAhead (State state) time =
    case Maybe.map (\now -> dayOf (State state) time - dayOf (State state) now) state.repliedAt of
        Just 0 ->
            timeOfDay (State state) time

        Just 1 ->
            "tomorrow " ++ timeOfDay (State state) time

        _ ->
            dateAndTime (State state) time


{-| The time whose date and clock in UTC are those of that time in the page's
zone.
-}
inZone : State -> Time.Posix -> Time.Posix
inZone (State state) time =
    let
        -- zoneOffset counts round the clock; a day needs the zone itself,
        -- taken to be from 10 hours behind UTC to under 14 ahead.
        offset : Int
        offset =
            modBy 1440 (state.offset + 600) - 600
    in
    Time.millisToPosix (Time.posixToMillis time + offset * 60000)


{-| The day the time falls on in the page's zone, in days since 1 Jan 1970.
-}
dayOf : State -> Time.Posix -> Int
dayOf state time =
    floor (toFloat (Time.posixToMillis (inZone state time)) / 86400000)


{-| D Mon HH:MM in the page's zone.
-}
dateAndTime : State -> Time.Posix -> String
dateAndTime state time =
    String.fromInt (Time.toDay Time.utc (inZone state time))
        ++ " "
        ++ monthName (Time.toMonth Time.utc (inZone state time))
        ++ " "
        ++ timeOfDay state time


weekdayName : Time.Weekday -> String
weekdayName weekday =
    case weekday of
        Time.Mon ->
            "Mon"

        Time.Tue ->
            "Tue"

        Time.Wed ->
            "Wed"

        Time.Thu ->
            "Thu"

        Time.Fri ->
            "Fri"

        Time.Sat ->
            "Sat"

        Time.Sun ->
            "Sun"


monthName : Time.Month -> String
monthName month =
    case month of
        Time.Jan ->
            "Jan"

        Time.Feb ->
            "Feb"

        Time.Mar ->
            "Mar"

        Time.Apr ->
            "Apr"

        Time.May ->
            "May"

        Time.Jun ->
            "Jun"

        Time.Jul ->
            "Jul"

        Time.Aug ->
            "Aug"

        Time.Sep ->
            "Sep"

        Time.Oct ->
            "Oct"

        Time.Nov ->
            "Nov"

        Time.Dec ->
            "Dec"


{-| Nothing for the initial state: there is no offset, reply or failure to keep.
-}
encode : State -> Maybe Encode.Value
encode (State state) =
    if State state == initial then
        Nothing

    else
        Just
            (Encode.object
                [ ( "offset", Encode.int state.offset )
                , ( "repliedAt", encodeTime state.repliedAt )
                , ( "failures", Encode.int state.failures )
                ]
            )


encodeTime : Maybe Time.Posix -> Encode.Value
encodeTime =
    Maybe.map (Time.posixToMillis >> Encode.int) >> Maybe.withDefault Encode.null


decoder : Decoder State
decoder =
    Decode.map3
        (\offset replied failures -> State { offset = offset, repliedAt = replied, failures = failures })
        (Decode.field "offset" Decode.int)
        (Decode.field "repliedAt" timeDecoder)
        (Decode.field "failures" Decode.int)


timeDecoder : Decoder (Maybe Time.Posix)
timeDecoder =
    Decode.nullable (Decode.map Time.millisToPosix Decode.int)
