module Connection exposing (State, clockRead, decoder, encode, failure, initial, line, replyTimed, success, zoneOffset)

{-| Whether the board polls get through, and what the page says when they do
not. Every function here is pure.
-}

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


{-| Counts a poll that did not reach docket: a network error, a timeout or a 5xx. Any other error leaves the count as it was.
-}
failure : Http.Error -> State -> State
failure error (State state) =
    let
        unreachable : Bool
        unreachable =
            case error of
                Http.NetworkError ->
                    True

                Http.Timeout ->
                    True

                Http.BadStatus status ->
                    status >= 500

                Http.BadUrl _ ->
                    False

                Http.BadBody _ ->
                    False
    in
    if unreachable then
        State { state | failures = state.failures + 1 }

    else
        State state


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
                    |> Maybe.map (\time -> " since " ++ localTime state.offset time)
                    |> Maybe.withDefault ""
        in
        Just ("No connection" ++ since ++ ": the board may be out of date.")


{-| HH:MM in the zone that is offset minutes ahead of UTC.
-}
localTime : Int -> Time.Posix -> String
localTime offset time =
    let
        local : Time.Posix
        local =
            Time.millisToPosix (Time.posixToMillis time + offset * 60000)

        twoDigits : Int -> String
        twoDigits n =
            String.padLeft 2 '0' (String.fromInt n)
    in
    twoDigits (Time.toHour Time.utc local) ++ ":" ++ twoDigits (Time.toMinute Time.utc local)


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
        (\offset repliedAt failures -> State { offset = offset, repliedAt = repliedAt, failures = failures })
        (Decode.field "offset" Decode.int)
        (Decode.field "repliedAt" timeDecoder)
        (Decode.field "failures" Decode.int)


timeDecoder : Decoder (Maybe Time.Posix)
timeDecoder =
    Decode.nullable (Decode.map Time.millisToPosix Decode.int)
