module State.Snapshot.Trends exposing (Metric, Range, Spread, Story, Trends, decoder)

{-| What GET /api/trends answers: one project's stories over the days shown, and
how each day's spread.
-}

import Json.Decode as Decode exposing (Decoder)
import State.Snapshot exposing (presentOr)


{-| project is "" when no project is shown, and folder when the one shown has
no story of the days shown. projects are the names of those with a story. days
are the days shown, oldest first, each as "2026-03-02".
-}
type alias Trends =
    { project : String
    , folder : String
    , projects : List String
    , days : List String
    , metrics : List Metric
    , stories : List Story
    }


{-| One thing followed over time: unit is "minutes" or "tokens", and spreads
has one for each day shown, Nothing for a day with no value.
-}
type alias Metric =
    { name : String
    , unit : String
    , spreads : List (Maybe Spread)
    }


{-| The median of a day, its middle half, and all but its top and bottom tenth;
a day with one value has the median alone.
-}
type alias Spread =
    { typical : Float
    , middle : Maybe Range
    , most : Maybe Range
    }


type alias Range =
    { from : Float
    , to : Float
    }


{-| A story of the days shown; time is when it closed on its day, as "14:30",
and values has one for each metric, in their order.
-}
type alias Story =
    { id : String
    , title : String
    , day : String
    , time : String
    , values : List (Maybe Float)
    }


decoder : Decoder Trends
decoder =
    Decode.map6 Trends
        (optional "project")
        (optional "folder")
        (Decode.field "projects" (Decode.list Decode.string))
        (Decode.field "days" (Decode.list Decode.string))
        (Decode.field "metrics" (Decode.list metricDecoder))
        (Decode.field "stories" (Decode.list storyDecoder))


{-| A text docket leaves out when it is blank.
-}
optional : String -> Decoder String
optional name =
    presentOr "" name Decode.string


metricDecoder : Decoder Metric
metricDecoder =
    Decode.map3 Metric
        (Decode.field "name" Decode.string)
        (Decode.field "unit" Decode.string)
        (Decode.field "days" (Decode.list (Decode.nullable spreadDecoder)))


spreadDecoder : Decoder Spread
spreadDecoder =
    Decode.map3 Spread
        (Decode.field "typical" Decode.float)
        (presentOr Nothing "middle" (Decode.map Just rangeDecoder))
        (presentOr Nothing "most" (Decode.map Just rangeDecoder))


rangeDecoder : Decoder Range
rangeDecoder =
    Decode.map2 Range (Decode.field "from" Decode.float) (Decode.field "to" Decode.float)


storyDecoder : Decoder Story
storyDecoder =
    Decode.map5 Story
        (Decode.field "id" Decode.string)
        (Decode.field "title" Decode.string)
        (Decode.field "day" Decode.string)
        (Decode.field "time" Decode.string)
        (Decode.field "values" (Decode.list (Decode.nullable Decode.float)))
