module Connection exposing (State, clockRead, decoder, encode, failure, initial, line, outcome, repliedAt, replyTimed, success, timeSince, zoneOffset)

{-| Whether the board polls get through, and what the page says when they do
not. Every function here is pure.
-}

import ConnectionRecord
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


{-| The sentence saying that the board may be old; Nothing until 2 polls in a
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
    let
        clock : String
        clock =
            timeOfDay (State state) time

        -- zoneOffset counts round the clock; a day needs the zone itself,
        -- taken to be from 10 hours behind UTC to under 14 ahead.
        offset : Int
        offset =
            modBy 1440 (state.offset + 600) - 600

        local : Time.Posix -> Time.Posix
        local utc =
            Time.millisToPosix (Time.posixToMillis utc + offset * 60000)

        day : Time.Posix -> Int
        day utc =
            floor (toFloat (Time.posixToMillis (local utc)) / 86400000)
    in
    case Maybe.map (\now -> day now - day time) state.repliedAt of
        Just 0 ->
            clock

        Just 1 ->
            "yesterday " ++ clock

        _ ->
            String.fromInt (Time.toDay Time.utc (local time)) ++ " " ++ monthName (Time.toMonth Time.utc (local time)) ++ " " ++ clock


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
