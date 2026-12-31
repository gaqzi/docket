module State.Snapshot.Trends exposing (Behind, BuiltEpic, Comparison, Day, Discussed, DiscussedRole, Discussion, Epic, Kind, Line, Metric, Number, Range, Rise, Spread, Standout, Story, Trends, Verdict, Work, decoder)

{-| What GET /api/trends answers: one project's stories over the days shown, and
how each day's spread.
-}

import Json.Decode as Decode exposing (Decoder)
import State.Snapshot exposing (presentOr)


{-| project is "" when no project is shown, and folder when the one shown has
no story of the days shown. projects are the names of those with a story,
verdict is whether the work got worse, Nothing with no story, day is the day
shown, Nothing in a report of an older page, discuss is what a session that
discusses it is told of, startAs the name a session is started under, Nothing
when none can be, workspace the folder sessions can be started in, "" when
docket has none, standOut are the stories that took far more than usual, the
one that stands out most first, standOutFactor how many times the typical one a
story takes more than to stand out, behind is what may be behind the verdict,
Nothing when nothing is compared, othersWorse are the names of the other
projects that got worse, builtAsOne are the epics built as one that
closed on the days shown, and days are the days shown, oldest first, each
as "2026-03-02".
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
    , discuss : Maybe Discussion
    , startAs : Maybe String
    , workspace : String
    , standOut : List Standout
    , behind : Maybe Behind
    , builtAsOne : List BuiltEpic
    , othersWorse : List String
    , standOutFactor : Float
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


{-| What a session that discusses the section is told of: with latest the
latest stories, else those of the last group of so many whose agents took most
tokens.
-}
type alias Discussion =
    { latest : Bool
    , of_ : Int
    , stories : List Discussed
    }


{-| What one story took; agentsTokens and mainTokens are 0 for none.
-}
type alias Discussed =
    { id : String
    , title : String
    , workingMinutes : Int
    , agentsTokens : Float
    , mainTokens : Float
    , roles : List DiscussedRole
    }


type alias DiscussedRole =
    { role : String
    , runs : Int
    , tokens : Float
    }


discussionDecoder : Decoder Discussion
discussionDecoder =
    Decode.map3 Discussion
        (presentOr False "latest" Decode.bool)
        (number "of")
        (Decode.field "stories" (Decode.list discussedDecoder))


discussedDecoder : Decoder Discussed
discussedDecoder =
    let
        tokens : String -> Decoder Float
        tokens name =
            presentOr 0 name Decode.float
    in
    Decode.map6 Discussed
        (Decode.field "id" Decode.string)
        (Decode.field "title" Decode.string)
        (Decode.field "workingMinutes" Decode.int)
        (tokens "agentsTokens")
        (tokens "mainTokens")
        (presentOr [] "roles" (Decode.list roleDecoder))


roleDecoder : Decoder DiscussedRole
roleDecoder =
    Decode.map3 DiscussedRole
        (Decode.field "role" Decode.string)
        (Decode.field "runs" Decode.int)
        (Decode.field "tokens" Decode.float)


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
    Decode.map8
        (\project folder projects verdict day days metrics stories ->
            Trends project folder projects verdict day days metrics stories
        )
        (optional "project")
        (optional "folder")
        (Decode.field "projects" (Decode.list Decode.string))
        verdictField
        dayField
        (Decode.field "days" (Decode.list Decode.string))
        (Decode.field "metrics" (Decode.list metricDecoder))
        (Decode.field "stories" (Decode.list storyDecoder))
        |> Decode.map2 (|>) (presentOr Nothing "discuss" (Decode.map Just discussionDecoder))
        |> Decode.map2 (|>) (presentOr Nothing "startAs" (Decode.map Just Decode.string))
        |> Decode.map2 (|>) (optional "workspace")
        |> Decode.map2 (|>) (presentOr [] "standOut" (Decode.list standoutDecoder))
        |> Decode.map2 (|>) (presentOr Nothing "behind" (Decode.map Just behindDecoder))
        |> Decode.map2 (|>) (presentOr [] "builtAsOne" (Decode.list builtDecoder))
        |> Decode.map2 (|>) (presentOr [] "othersWorse" (Decode.list Decode.string))
        -- 2 in a report of an older page.
        |> Decode.map2 (|>) (presentOr 2 "standOutFactor" Decode.float)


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


{-| A story that stands out: by is the metric it took the most times the usual
one of, times how many, and numbers has one for each metric a story can stand
out by that it has and docket compared.
-}
type alias Standout =
    { id : String
    , title : String
    , by : String
    , times : Float
    , numbers : List Number
    , roles : List DiscussedRole
    }


{-| What a story took of a metric and what was usual; over is that it stands out
by it.
-}
type alias Number =
    { name : String
    , unit : String
    , value : Float
    , usual : Float
    , over : Bool
    }


standoutDecoder : Decoder Standout
standoutDecoder =
    Decode.map6 Standout
        (Decode.field "id" Decode.string)
        (Decode.field "title" Decode.string)
        (Decode.field "by" Decode.string)
        (Decode.field "times" Decode.float)
        (Decode.field "numbers" (Decode.list numberDecoder))
        (presentOr [] "roles" (Decode.list roleDecoder))


numberDecoder : Decoder Number
numberDecoder =
    Decode.map5 Number
        (Decode.field "name" Decode.string)
        (Decode.field "unit" Decode.string)
        (Decode.field "value" Decode.float)
        (Decode.field "usual" Decode.float)
        (presentOr False "over" Decode.bool)


{-| What may be behind the verdict: the work of the last group and of the one
before, the epic many of the last are of, and the roles that rose most.
-}
type alias Behind =
    { last : Work
    , before : Work
    , epic : Maybe Epic
    , rose : List Rise
    }


{-| How many stories of each kind a group has.
-}
type alias Work =
    { features : Int
    , bugs : Int
    , tasks : Int
    }


{-| stories is how many of the last group have it.
-}
type alias Epic =
    { id : String
    , title : String
    , stories : Int
    }


{-| What a role took a story, as means of the group before and of the last.
-}
type alias Rise =
    { role : String
    , was : Float
    , mean : Float
    }


behindDecoder : Decoder Behind
behindDecoder =
    let
        work : Decoder Work
        work =
            Decode.map3 Work
                (Decode.field "features" Decode.int)
                (Decode.field "bugs" Decode.int)
                (Decode.field "tasks" Decode.int)
    in
    Decode.map4 Behind
        (Decode.field "last" work)
        (Decode.field "before" work)
        (presentOr Nothing "epic" (Decode.map Just epicDecoder))
        (presentOr [] "rose" (Decode.list riseDecoder))


epicDecoder : Decoder Epic
epicDecoder =
    Decode.map3 Epic
        (Decode.field "id" Decode.string)
        (Decode.field "title" Decode.string)
        (Decode.field "stories" Decode.int)


riseDecoder : Decoder Rise
riseDecoder =
    Decode.map3 Rise
        (Decode.field "role" Decode.string)
        (Decode.field "was" Decode.float)
        (Decode.field "mean" Decode.float)


{-| An epic built as one; tokens are those of all its roles and kinds.
-}
type alias BuiltEpic =
    { id : String
    , title : String
    , workingMinutes : Int
    , tokens : Float
    }


builtDecoder : Decoder BuiltEpic
builtDecoder =
    Decode.map4 BuiltEpic
        (Decode.field "id" Decode.string)
        (Decode.field "title" Decode.string)
        (Decode.field "workingMinutes" Decode.int)
        (Decode.field "tokens" Decode.float)
