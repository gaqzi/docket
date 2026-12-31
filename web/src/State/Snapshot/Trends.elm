module State.Snapshot.Trends exposing (Comparison, Day, Kind, Line, Metric, Range, Spread, Story, Trends, Verdict, decoder)

{-| What GET /api/trends answers: one project's stories over the days shown, and
how each day's spread.
-}

import Json.Decode as Decode exposing (Decoder)
import State.Snapshot exposing (presentOr)


{-| project is "" when no project is shown, and folder when the one shown has
no story of the days shown. projects are the names of those with a story,
verdict is whether the work got worse, Nothing with no story, day is the day
shown, Nothing in a report of an older page, and days
are the days shown, oldest first, each as "2026-03-02".
-}
type alias Trends =
    { project : String
    , folder : String
    , projects : List String
    , verdict : Maybe Verdict
    , day : Maybe Day
    , days : List String
    , metrics : List Metric
    , stories : List Story
    }


{-| The day shown, as "2026-03-02": relative is "today", "yesterday" or "",
partial is that the costs of its last hour or two are not logged yet, and before
and after ask for the days that lead from it, "" for yesterday, Nothing where
there is none.
-}
type alias Day =
    { date : String
    , relative : String
    , partial : Bool
    , before : Maybe String
    , after : Maybe String
    }


dayDecoder : Decoder Day
dayDecoder =
    Decode.map5 Day
        (Decode.field "day" Decode.string)
        (optional "relative")
        (presentOr False "partial" Decode.bool)
        (presentOr Nothing "before" (Decode.map Just Decode.string))
        (presentOr Nothing "after" (Decode.map Just Decode.string))


{-| The day shown, which a report of an older page lacks.
-}
dayField : Decoder (Maybe Day)
dayField =
    presentOr False "day" (Decode.succeed True)
        |> Decode.andThen
            (\present ->
                if present then
                    Decode.map Just dayDecoder

                else
                    Decode.succeed Nothing
            )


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
    Decode.map8 Trends
        (optional "project")
        (optional "folder")
        (Decode.field "projects" (Decode.list Decode.string))
        verdictField
        dayField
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


{-| Whether the work got worse: the heading, how many stories the project has,
how many it takes to compare and to compare in full, the numbers of the two
groups compared, and a line for each metric.
-}
type alias Verdict =
    { heading : String
    , stories : Int
    , needed : Int
    , full : Int
    , last : Int
    , before : Int
    , lines : List Line
    }


{-| What one metric did: have is how many stories have it, and compared is
Nothing when those are too few.
-}
type alias Line =
    { name : String
    , unit : String
    , have : Int
    , compared : Maybe Comparison
    }


{-| The typical story of the last group and of the one before; change is in
percent, mark is "worse", "better", "not judged" or "", and only a metric of
tokens has kinds.
-}
type alias Comparison =
    { typical : Float
    , was : Float
    , change : Maybe Float
    , mark : String
    , kinds : List Kind
    }


type alias Kind =
    { name : String
    , typical : Float
    , was : Float
    , worse : Bool
    }


{-| The verdict, which docket leaves out with no story.
-}
verdictField : Decoder (Maybe Verdict)
verdictField =
    presentOr Nothing "verdict" (Decode.map Just verdictDecoder)


verdictDecoder : Decoder Verdict
verdictDecoder =
    Decode.map7 Verdict
        (Decode.field "heading" Decode.string)
        (Decode.field "stories" Decode.int)
        (Decode.field "needed" Decode.int)
        (Decode.field "full" Decode.int)
        (number "last")
        (number "before")
        (Decode.field "lines" (Decode.list lineDecoder))


{-| A number docket leaves out when it is 0.
-}
number : String -> Decoder Int
number name =
    presentOr 0 name Decode.int


lineDecoder : Decoder Line
lineDecoder =
    Decode.map4 Line
        (Decode.field "name" Decode.string)
        (Decode.field "unit" Decode.string)
        (Decode.field "have" Decode.int)
        (presentOr Nothing "compared" (Decode.map Just comparisonDecoder))


comparisonDecoder : Decoder Comparison
comparisonDecoder =
    Decode.map5 Comparison
        (Decode.field "typical" Decode.float)
        (Decode.field "was" Decode.float)
        (presentOr Nothing "change" (Decode.map Just Decode.float))
        (optional "mark")
        (presentOr [] "kinds" (Decode.list kindDecoder))


kindDecoder : Decoder Kind
kindDecoder =
    Decode.map4 Kind
        (Decode.field "name" Decode.string)
        (Decode.field "typical" Decode.float)
        (Decode.field "was" Decode.float)
        (presentOr False "worse" Decode.bool)
