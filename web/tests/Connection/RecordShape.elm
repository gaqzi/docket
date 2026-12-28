module Connection.RecordShape exposing (Entry(..), Load, Outcome, Run, Shape, Tests, aLoad, aRun, at, encodeLoad, loadShape, loadsShape, noTests, outcome, shape, textShape)

{-| The connection record as the story's design gives it, built from scratch so
that what the page writes is compared whole, whatever order its keys are in.
-}

import Dict
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode


type alias Load =
    { page : String
    , at : Int
    , how : String
    , served : String
    , answered : Maybe Int
    , entries : List Entry
    }


type Entry
    = Hidden Int
    | Shown Int
    | Reload Int
    | Failed Run


type alias Run =
    { first : Int
    , last : Int
    , answered : Maybe Int
    , outcomes : List Outcome
    , tests : Tests
    }


type alias Outcome =
    { name : String, count : Int, shortest : Int, longest : Int }


type alias Tests =
    { made : Int, offline : Int, worker : Int, other : Int, otherFirst : Maybe Int }


{-| So many milliseconds after 2026-12-25T14:00:00.000Z.
-}
at : Int -> Int
at millis =
    1798207200000 + millis


{-| A load started a minute before 14:00 that has had no answer,
with `entries` empty.
-}
aLoad : String -> Load
aLoad page =
    { page = page, at = at -60000, how = "navigate", served = "worker", answered = Nothing, entries = [] }


{-| An unanswered run of one timeout of 10 s with no test, sent at 14:00.
-}
aRun : Run
aRun =
    { first = at 0, last = at 10000, answered = Nothing, outcomes = [ outcome "timeout" 1 10000 10000 ], tests = noTests }


outcome : String -> Int -> Int -> Int -> Outcome
outcome name count shortest longest =
    { name = name, count = count, shortest = shortest, longest = longest }


noTests : Tests
noTests =
    { made = 0, offline = 0, worker = 0, other = 0, otherFirst = Nothing }


encodeLoad : Load -> Encode.Value
encodeLoad load =
    Encode.object
        [ ( "page", Encode.string load.page )
        , ( "at", Encode.int load.at )
        , ( "how", Encode.string load.how )
        , ( "served", Encode.string load.served )
        , ( "answered", encodeTime load.answered )
        , ( "entries", Encode.list encodeEntry load.entries )
        ]


encodeEntry : Entry -> Encode.Value
encodeEntry entry =
    case entry of
        Hidden time ->
            Encode.object [ ( "hidden", Encode.int time ) ]

        Shown time ->
            Encode.object [ ( "shown", Encode.int time ) ]

        Reload time ->
            Encode.object [ ( "reload", Encode.int time ) ]

        Failed run ->
            Encode.object [ ( "failed", encodeRun run ) ]


encodeRun : Run -> Encode.Value
encodeRun run =
    Encode.object
        [ ( "first", Encode.int run.first )
        , ( "last", Encode.int run.last )
        , ( "answered", encodeTime run.answered )
        , ( "outcomes", Encode.object (List.map encodeOutcome run.outcomes) )
        , ( "tests"
          , Encode.object
                [ ( "made", Encode.int run.tests.made )
                , ( "offline", Encode.int run.tests.offline )
                , ( "worker", Encode.int run.tests.worker )
                , ( "other", Encode.int run.tests.other )
                , ( "otherFirst", encodeTime run.tests.otherFirst )
                ]
          )
        ]


encodeOutcome : Outcome -> ( String, Encode.Value )
encodeOutcome held =
    ( held.name
    , Encode.object
        [ ( "count", Encode.int held.count )
        , ( "shortest", Encode.int held.shortest )
        , ( "longest", Encode.int held.longest )
        ]
    )


encodeTime : Maybe Int -> Encode.Value
encodeTime =
    Maybe.map Encode.int >> Maybe.withDefault Encode.null


{-| A JSON value with each object's keys in order, so that == compares all of it.
-}
type Shape
    = Object (List ( String, Shape ))
    | Array (List Shape)
    | Number Float
    | Text String
    | Flag Bool
    | Null


shapeDecoder : Decoder Shape
shapeDecoder =
    Decode.oneOf
        [ Decode.map Number Decode.float
        , Decode.map Text Decode.string
        , Decode.map Flag Decode.bool
        , Decode.null Null
        , Decode.map Array (Decode.list (Decode.lazy (\_ -> shapeDecoder)))
        , Decode.map (Dict.fromList >> Dict.toList >> Object) (Decode.keyValuePairs (Decode.lazy (\_ -> shapeDecoder)))
        ]


shape : Encode.Value -> Result String Shape
shape =
    Decode.decodeValue shapeDecoder >> Result.mapError Decode.errorToString


textShape : String -> Result String Shape
textShape =
    Decode.decodeString shapeDecoder >> Result.mapError Decode.errorToString


loadShape : Load -> Result String Shape
loadShape =
    encodeLoad >> shape


loadsShape : List Load -> Result String Shape
loadsShape =
    Encode.list encodeLoad >> shape
