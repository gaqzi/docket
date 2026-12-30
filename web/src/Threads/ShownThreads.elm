module Threads.ShownThreads exposing (Briefing, ShownGroup, SourceLine(..), StackPlace(..), Stop(..), TopicPlace(..), answerOf, briefingElementId, briefingStops, groupKeyOf, hasStack, placeOf, shownCard, shownCardsInOrder, shownLanes, shownSources, sourceLines, stacks, startHere, startStop, startingAt, stopAfter, stopsOf, threadOf, threadsUnder, topicPlaces, typedIn)

{-| Which threads the page shows and in which order, the stops the keys go
through among them, and where the owner's attention is. Every function here is
pure.
-}

import Dict exposing (Dict)
import Kit.Keys as Keys
import Set exposing (Set)
import State.Changes.ChangedThreads as ChangedThreads
import State.Changes.RemovedSessions as RemovedSessions
import State.Changes.ShownSnapshot exposing (drawnCard, stackRemovals)
import State.Changes.UnsentChanges as UnsentChanges
import State.Snapshot as Snapshot exposing (Card, Session, Snapshot, Status(..))
import Threads.CardView as CardView
import Threads.PageOrder exposing (Group, PageOrder)


{-| What a project holds at a session's place: its stack, or the line of its
removal.
-}
type StackPlace
    = Stacked Session (List ShownGroup)
    | Gone RemovedSessions.RemovedSession


{-| A source group the page draws: the set it is of; its cards, led by the
first; and the thread it stands under, when that one is drawn above it.
-}
type alias ShownGroup =
    { set : String
    , first : Card
    , cards : List Card
    , under : Maybe String
    }


{-| One thing the keys can go to, and so where the owner can be.
-}
type Stop
    = ThreadStop String
    | BriefingStop Briefing


{-| A briefing as a stop: known by the set of threads under it, so that it stays
the same one when the first of them goes.
-}
type alias Briefing =
    { session : String
    , set : String
    }


briefingElementId : Briefing -> String
briefingElementId briefing =
    "briefing-" ++ briefing.session ++ "-" ++ briefing.set


{-| The thread a stop is, for what acts on a thread.
-}
threadOf : Stop -> Maybe String
threadOf stop =
    case stop of
        ThreadStop card ->
            Just card

        BriefingStop _ ->
            Nothing


{-| The card with the id, when it is shown.
-}
shownCard : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> String -> Maybe Snapshot.Card
shownCard model id =
    shownCardsInOrder model
        |> List.filter (\c -> c.id == id)
        |> List.head


{-| For each group of a session's stack, the briefing the keys stop at over its
cards, when there is one: where it is drawn whole.
-}
briefingStops : String -> List ShownGroup -> List (Maybe Briefing)
briefingStops session groups =
    List.map2
        (\group line ->
            if line == WholeLine && not (List.isEmpty group.first.briefingDoc) then
                Just { session = session, set = group.set }

            else
                Nothing
        )
        groups
        (sourceLines groups)


{-| The stops of a session's stack with these groups, in the order the keys go
through them.
-}
stopsOf : String -> List ShownGroup -> List Stop
stopsOf session groups =
    List.concat
        (List.map2
            (\briefing group -> List.filterMap (Maybe.map BriefingStop) [ briefing ] ++ List.map (.id >> ThreadStop) group.cards)
            (briefingStops session groups)
            groups
        )


{-| The ids of the threads under a briefing: those of every group of its set,
wherever on the stack it is drawn.
-}
threadsUnder : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> Briefing -> List String
threadsUnder model briefing =
    shownProjects model
        |> List.concatMap Tuple.second
        |> List.filter (\( session, _ ) -> session.session == briefing.session)
        |> List.concatMap Tuple.second
        |> List.filter (\group -> group.set == briefing.set)
        |> List.concatMap (.cards >> List.map .id)


{-| The stops of each shown stack, in page order.
-}
stacks : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> List (List Stop)
stacks model =
    shownProjects model
        |> List.concatMap Tuple.second
        |> List.map (\( session, groups ) -> stopsOf session.session groups)


{-| The stop to start at: the card to start with, or its briefing when that card
is the top one under it.
-}
startStop : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> Maybe Stop
startStop model =
    Maybe.map (startingAt (List.concat (stacks model))) (startHere model)


{-| Where the owner starts for a thread among these stops: at its briefing when
that stands right before it, and otherwise at the thread.
-}
startingAt : List Stop -> String -> Stop
startingAt stops card =
    case stops of
        (BriefingStop briefing) :: (((ThreadStop next) :: _) as later) ->
            if next == card then
                BriefingStop briefing

            else
                startingAt later card

        _ :: later ->
            startingAt later card

        [] ->
            ThreadStop card


{-| The stop `offset` places from the focused one in its stack, clamped to the
stack's ends; the one to start at when nothing shown is focused.
-}
stopAfter : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder, focused : Maybe Stop } -> Int -> Maybe Stop
stopAfter model offset =
    case model.focused of
        Nothing ->
            startStop model

        Just focused ->
            stacks model
                |> List.filter (List.member focused)
                |> List.head
                |> Maybe.map (Keys.neighbour focused offset)
                |> Maybe.withDefault (startStop model)


typedIn : { page | typed : Dict String String } -> String -> String
typedIn model card =
    Maybe.withDefault "" (Dict.get card model.typed)


{-| The projects the page draws, in the order the page keeps: each with what
stands at its sessions' places.
-}
shownLanes : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> List ( String, List ( String, StackPlace ) )
shownLanes model =
    let
        removals : List RemovedSessions.RemovedSession
        removals =
            stackRemovals model

        entry : String -> ( String, List Group ) -> Maybe ( String, StackPlace )
        entry project (( id, _ ) as stack) =
            case List.filter (\r -> r.session == id) removals of
                removal :: _ ->
                    if removal.project == project then
                        Just ( id, Gone removal )

                    else
                        Nothing

                [] ->
                    shownStack model project stack
                        |> Maybe.map (\( s, shown ) -> ( id, Stacked s shown ))
    in
    model.order
        |> List.map (\( project, lane ) -> ( project, List.filterMap (entry project) lane ))
        |> List.filter (not << List.isEmpty << Tuple.second)


{-| The projects with a stack the page draws: each with its sessions and their
source groups.
-}
shownProjects : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> List ( String, List ( Session, List ShownGroup ) )
shownProjects model =
    let
        stacked : ( String, StackPlace ) -> Maybe ( Session, List ShownGroup )
        stacked ( _, entry ) =
            case entry of
                Stacked s shown ->
                    Just ( s, shown )

                Gone _ ->
                    Nothing
    in
    shownLanes model
        |> List.map (\( project, entries ) -> ( project, List.filterMap stacked entries ))
        |> List.filter (not << List.isEmpty << Tuple.second)


{-| A stack with the cards the page draws; Nothing when the snapshot no longer
holds its session.
-}
shownStack : { page | board : Snapshot } -> String -> ( String, List Group ) -> Maybe ( Session, List ShownGroup )
shownStack model project ( id, groups ) =
    model.board.sessions
        |> List.filter (\s -> s.session == id && s.project == project)
        |> List.head
        |> Maybe.map (\s -> ( s, shownGroups s groups ))


shownGroups : Session -> List Group -> List ShownGroup
shownGroups session =
    List.foldl
        (\group above -> Maybe.withDefault above (Maybe.map (\shown -> shown :: above) (shownGroup session above group)))
        []
        >> List.reverse


{-| The group as drawn below the groups above it; Nothing when the session holds
none of its cards.
-}
shownGroup : Session -> List ShownGroup -> Group -> Maybe ShownGroup
shownGroup session above group =
    let
        drawnAbove : String -> Bool
        drawnAbove thread =
            List.any (\g -> List.any (\c -> c.id == thread) g.cards) above
    in
    case
        group.ids
            |> List.filterMap (\id -> List.head (List.filter (\c -> c.id == id) session.cards))
    of
        first :: rest ->
            Just
                { set = group.set
                , first = first
                , cards = first :: rest
                , under =
                    group.follows
                        |> Maybe.andThen
                            (\thread ->
                                if drawnAbove thread then
                                    Just thread

                                else
                                    Nothing
                            )
                }

        [] ->
            Nothing


{-| Where a source group stands: under no topic, first under the heading of its
topic, or further down under the same heading.
-}
type TopicPlace
    = NoTopic
    | FirstOfTopic String
    | WithinTopic


{-| Each source group of a stack with its place. A topic has one heading over the
groups that stand one after another, and none when its only source there has its
name. A group under a thread counts for no heading and ends no run of a topic: it
is indented when its thread is.
-}
topicPlaces : List ShownGroup -> List ( TopicPlace, ShownGroup )
topicPlaces groups =
    let
        headings : Dict String TopicPlace
        headings =
            groups
                |> List.filter (\group -> group.under == Nothing)
                |> headedRuns
                |> List.map (\( place, group ) -> ( group.first.id, place ))
                |> Dict.fromList

        placeGroup : ShownGroup -> ( List ( TopicPlace, ShownGroup ), Set String ) -> ( List ( TopicPlace, ShownGroup ), Set String )
        placeGroup group ( placed, indented ) =
            let
                place : TopicPlace
                place =
                    case group.under of
                        Just thread ->
                            if Set.member thread indented then
                                WithinTopic

                            else
                                NoTopic

                        Nothing ->
                            Maybe.withDefault NoTopic (Dict.get group.first.id headings)
            in
            ( ( place, group ) :: placed
            , if place == NoTopic then
                indented

              else
                List.foldl (.id >> Set.insert) indented group.cards
            )
    in
    List.foldl placeGroup ( [], Set.empty ) groups
        |> Tuple.first
        |> List.reverse


{-| The places of the groups under no thread.
-}
headedRuns : List ShownGroup -> List ( TopicPlace, ShownGroup )
headedRuns groups =
    let
        placed : List ShownGroup -> List ( TopicPlace, ShownGroup )
        placed run =
            case run of
                group :: rest ->
                    if group.first.topic == "" || List.all (\g -> g.first.source == g.first.topic) run then
                        List.map (Tuple.pair NoTopic) run

                    else
                        ( FirstOfTopic group.first.topic, group ) :: List.map (Tuple.pair WithinTopic) rest

                [] ->
                    []
    in
    List.concatMap placed (List.foldr joinTopic [] groups)


{-| The group at the head of the runs of one topic: in the first run when that
is of its topic, and otherwise in a run of its own.
-}
joinTopic : ShownGroup -> List (List ShownGroup) -> List (List ShownGroup)
joinTopic group runs =
    case runs of
        ((next :: _) as run) :: later ->
            if next.first.topic == group.first.topic then
                (group :: run) :: later

            else
                [ group ] :: runs

        _ ->
            [ group ] :: runs


{-| What a source group has over its cards: no line, its source's name with the
first line of a briefing that is drawn whole higher up, or its source's name
with its whole briefing.
-}
type SourceLine
    = NoLine
    | RepeatedLine
    | WholeLine


{-| The source line of each group of a stack. A set's briefing is drawn whole
once, at its first group that has it.
-}
sourceLines : List ShownGroup -> List SourceLine
sourceLines =
    List.foldl (\group ( above, lines ) -> ( group :: above, sourceLine above group :: lines )) ( [], [] )
        >> Tuple.second
        >> List.reverse


{-| The source line of a group under the groups above it, nearest first.
-}
sourceLine : List ShownGroup -> ShownGroup -> SourceLine
sourceLine above group =
    if Maybe.map .set (readsOnFrom group above) == Just group.set then
        NoLine

    else if List.any (\other -> other.set == group.set) above then
        RepeatedLine

    else
        WholeLine


{-| The group above that the owner has read last when they come to this one, as
far as its source line goes: the nearest, but a group that is no follow-up looks
past the follow-ups with its own source and briefing.
-}
readsOnFrom : ShownGroup -> List ShownGroup -> Maybe ShownGroup
readsOnFrom group above =
    case above of
        near :: further ->
            if group.under == Nothing && near.under /= Nothing && near.first.source == group.first.source && near.first.briefing == group.first.briefing then
                readsOnFrom group further

            else
                Just near

        [] ->
            Nothing


{-| Each topic heading and source the page draws, with its project, in page order.
-}
shownSources : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> List ( String, String )
shownSources model =
    shownProjects model
        |> List.concatMap Tuple.second
        |> List.concatMap (\( session, groups ) -> List.map (\name -> ( name, session.project )) (List.concatMap namesOf (topicPlaces groups)))


{-| The topic heading over the group, when it has one, and its source.
-}
namesOf : ( TopicPlace, ShownGroup ) -> List String
namesOf ( place, { first } ) =
    case place of
        FirstOfTopic topic ->
            [ topic, first.source ]

        _ ->
            [ first.source ]


{-| The cards the page draws, in page order.
-}
shownCardsInOrder : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> List Card
shownCardsInOrder model =
    shownProjects model
        |> List.concatMap Tuple.second
        |> List.concatMap (Tuple.second >> List.concatMap .cards)


{-| The key of the source group that the card leads.
-}
groupKeyOf : { page | groupKeys : Dict String String } -> Card -> String
groupKeyOf model first =
    Maybe.withDefault first.id (Dict.get first.id model.groupKeys)


hasStack : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> String -> Bool
hasStack model id =
    shownProjects model
        |> List.concatMap Tuple.second
        |> List.any (\( session, _ ) -> session.session == id)


{-| Where the owner's attention is on a card, held to the shape the card had when
a press not yet released began, where that differs.
-}
placeOf : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder, focused : Maybe Stop, typing : Maybe String, typed : Dict String String, pressed : Maybe (Dict String { held | drawn : CardView.Drawn }) } -> Card -> CardView.Place
placeOf model card =
    let
        live : CardView.Place
        live =
            livePlaceOf model card
    in
    case Maybe.map .drawn (Maybe.andThen (Dict.get card.id) model.pressed) of
        Just drawn ->
            if drawn == CardView.drawnAs (answerOf (drawnCard model card)) live then
                live

            else
                CardView.Held drawn live

        Nothing ->
            live


{-| Where the owner's attention is on a card: typing in it, on it, the card to
start with, or elsewhere.
-}
livePlaceOf : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder, focused : Maybe Stop, typing : Maybe String, typed : Dict String String } -> Card -> CardView.Place
livePlaceOf model card =
    if model.typing == Just card.id then
        CardView.Typing (Maybe.withDefault "" (Dict.get card.id model.typed))

    else if model.focused == Just (ThreadStop card.id) then
        CardView.Focused

    else if model.focused == Nothing && startHere model == Just card.id then
        CardView.StartHere

    else
        CardView.NoPlace


{-| The card to start with: the first open card in the order the page draws them.
-}
startHere : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> Maybe String
startHere model =
    shownCardsInOrder model
        |> List.filter (\c -> (drawnCard model c).status == Open)
        |> List.head
        |> Maybe.map .id


{-| How a card is answered: an answer equal to one of its options is picked,
any other answer is typed.
-}
answerOf : Card -> CardView.Answer
answerOf card =
    case card.status of
        Later ->
            CardView.Parked

        Answered ->
            if List.member card.answer card.options then
                CardView.Picked card.answer

            else
                CardView.Typed card.answer

        _ ->
            CardView.Open
