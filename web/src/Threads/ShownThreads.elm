module Threads.ShownThreads exposing (ShownGroup, SourceLine(..), StackPlace(..), TopicPlace(..), answerOf, cardAfter, drawnBriefings, groupKeyOf, hasStack, placeOf, shownCard, shownCardsInOrder, shownLanes, shownSources, sourceLines, stacks, startHere, topicPlaces, typedIn)

{-| Which threads the page shows and in which order, and where the owner's
attention is among their cards. Every function here is pure.
-}

import Dict exposing (Dict)
import Kit.Keys as Keys
import Kit.RichText as RichText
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


{-| A source group the page draws: its cards, led by the first; the thread it
stands under, when that one is drawn above it; and whether the page's order put
it under a thread, drawn or not.
-}
type alias ShownGroup =
    { first : Card
    , cards : List Card
    , under : Maybe String
    , placedUnderThread : Bool
    }


{-| The card with the id, when it is shown.
-}
shownCard : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> String -> Maybe Snapshot.Card
shownCard model id =
    shownCardsInOrder model
        |> List.filter (\c -> c.id == id)
        |> List.head


{-| The shown card ids of each stack, in page order.
-}
stacks : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder } -> List (List String)
stacks model =
    shownProjects model
        |> List.concatMap Tuple.second
        |> List.map (Tuple.second >> List.concatMap (.cards >> List.map .id))


{-| The card `offset` places from the focused one in its stack, clamped to the
stack's ends; the Start here card when nothing is focused.
-}
cardAfter : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder, focused : Maybe String } -> Int -> Maybe String
cardAfter model offset =
    case model.focused of
        Nothing ->
            startHere model

        Just focused ->
            stacks model
                |> List.filter (List.member focused)
                |> List.head
                |> Maybe.map (Keys.neighbour focused offset)
                |> Maybe.withDefault (startHere model)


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
                { first = first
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
                , placedUnderThread = group.follows /= Nothing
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


{-| What a source group has over its cards: no line, its source's name, or its
source's name with its briefing.
-}
type SourceLine
    = NoLine
    | NameAlone
    | WholeLine


{-| The source line of each group of a stack, so that a follow-up between the
groups of a source does not repeat that source's briefing.
-}
sourceLines : List ShownGroup -> List SourceLine
sourceLines =
    List.foldl (\group ( above, lines ) -> ( group :: above, sourceLine above group :: lines )) ( [], [] )
        >> Tuple.second
        >> List.reverse


{-| For each group of a stack with its source line, the briefing that stands
drawn for it: its own under a whole line, otherwise that of the nearest whole
line above with its source and topic, and an empty one when there is no such
line.
-}
drawnBriefings : List ( ShownGroup, SourceLine ) -> List RichText.Doc
drawnBriefings =
    let
        add : ( ShownGroup, SourceLine ) -> ( Dict ( String, String ) RichText.Doc, List RichText.Doc ) -> ( Dict ( String, String ) RichText.Doc, List RichText.Doc )
        add ( group, line ) ( drawn, found ) =
            let
                key : ( String, String )
                key =
                    ( group.first.source, group.first.topic )
            in
            if line == WholeLine then
                ( Dict.insert key group.first.briefingDoc drawn, group.first.briefingDoc :: found )

            else
                ( drawn, Maybe.withDefault [] (Dict.get key drawn) :: found )
    in
    List.foldl add ( Dict.empty, [] )
        >> Tuple.second
        >> List.reverse


{-| The source line of a group under the groups above it, nearest first.
-}
sourceLine : List ShownGroup -> ShownGroup -> SourceLine
sourceLine above group =
    let
        same : ShownGroup -> Bool
        same other =
            other.first.source == group.first.source && other.first.topic == group.first.topic

        -- the groups directly above that the order put under a thread, and
        -- the ones from the first that it did not
        ( between, fromBase ) =
            splitWhile .placedUnderThread [] above

        sameBase : Bool
        sameBase =
            List.any same (List.take 1 fromBase)

        -- the line a group further up already has for this one: repeated
        -- unless all passed since are of its source, each of its topic or
        -- under a thread
        repeated : List ShownGroup -> SourceLine
        repeated passed =
            if List.all (\g -> g.first.source == group.first.source && (g.first.topic == group.first.topic || g.under /= Nothing)) passed then
                NoLine

            else
                NameAlone
    in
    if group.under /= Nothing then
        if List.any same (List.take 1 above) then
            NoLine

        else if sameBase || List.any same between then
            NameAlone

        else
            WholeLine

    else if (group.placedUnderThread || not (List.isEmpty between)) && sameBase then
        repeated between

    else
        let
            -- the groups directly above that are drawn under a thread, and the
            -- ones from the first that is not
            ( underRun, fromHead ) =
                splitWhile (\g -> g.under /= Nothing) [] above
        in
        if List.any (\head -> same head && head.placedUnderThread) (List.take 1 fromHead) then
            -- a follow-up whose thread has left heads the groups under it
            repeated underRun

        else
            WholeLine


{-| The groups at the head of the list that hold, added to those found, and the
rest.
-}
splitWhile : (ShownGroup -> Bool) -> List ShownGroup -> List ShownGroup -> ( List ShownGroup, List ShownGroup )
splitWhile holds found groups =
    case groups of
        group :: rest ->
            if holds group then
                splitWhile holds (group :: found) rest

            else
                ( found, groups )

        [] ->
            ( found, [] )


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
placeOf : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder, focused : Maybe String, typing : Maybe String, typed : Dict String String, pressed : Maybe (Dict String { held | drawn : CardView.Drawn }) } -> Card -> CardView.Place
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
livePlaceOf : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark, order : PageOrder, focused : Maybe String, typing : Maybe String, typed : Dict String String } -> Card -> CardView.Place
livePlaceOf model card =
    if model.typing == Just card.id then
        CardView.Typing (Maybe.withDefault "" (Dict.get card.id model.typed))

    else if model.focused == Just card.id then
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
