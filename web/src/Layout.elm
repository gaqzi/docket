module Layout exposing (Layout, decoder, empty, encode, groupKeys, update, updateKeeping)

{-| The order the page keeps: project, then session id, then source groups
(the source and the ids of its cards). It is held in memory only. A lane,
stack, group or card that appears goes after every one of its kind already
shown, so the card the owner is answering does not move.
-}

import Board exposing (Status(..))
import Dict exposing (Dict)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Set exposing (Set)


type alias Layout =
    List ( String, List ( String, List ( String, List String ) ) )


empty : Layout
empty =
    []


{-| The layout as the report keeps it, so a restored page draws the order the owner saw.
-}
encode : Layout -> Encode.Value
encode layout =
    Encode.list
        (\( project, stacks ) ->
            Encode.object
                [ ( "project", Encode.string project )
                , ( "stacks"
                  , Encode.list
                        (\( session, groupList ) ->
                            Encode.object
                                [ ( "session", Encode.string session )
                                , ( "groups"
                                  , Encode.list
                                        (\( source, ids ) ->
                                            Encode.object
                                                [ ( "source", Encode.string source )
                                                , ( "ids", Encode.list Encode.string ids )
                                                ]
                                        )
                                        groupList
                                  )
                                ]
                        )
                        stacks
                  )
                ]
        )
        layout


decoder : Decoder Layout
decoder =
    Decode.list
        (Decode.map2 Tuple.pair
            (Decode.field "project" Decode.string)
            (Decode.field "stacks"
                (Decode.list
                    (Decode.map2 Tuple.pair
                        (Decode.field "session" Decode.string)
                        (Decode.field "groups"
                            (Decode.list
                                (Decode.map2 Tuple.pair
                                    (Decode.field "source" Decode.string)
                                    (Decode.field "ids" (Decode.list Decode.string))
                                )
                            )
                        )
                    )
                )
            )
        )


{-| Brings the layout up to the sessions: what has no unsent card is dropped, but
for the stack of a session docket started or one flagged idle, and what is new is added after what stays, in the board's order.
-}
update : List Board.Session -> Layout -> Layout
update =
    updateKeeping []


{-| As update, but the stacks named by project and session stay, or are added,
whatever the board holds of them.
-}
updateKeeping : List ( String, String ) -> List Board.Session -> Layout -> Layout
updateKeeping keep sessions layout =
    let
        kept : Board.Session -> Bool
        kept s =
            List.member ( s.project, s.session ) keep

        onBoard : List ( ( String, String ), List Board.Card )
        onBoard =
            List.filterMap
                (\s ->
                    let
                        cards : List Board.Card
                        cards =
                            List.filter (\c -> c.status /= Sent && c.status /= Withdrawn) s.cards
                    in
                    if List.isEmpty cards && s.firstPrompt == Nothing && s.idleSince == Nothing && not (kept s) then
                        Nothing

                    else
                        Just ( ( s.project, s.session ), cards )
                )
                sessions

        live : List ( ( String, String ), List Board.Card )
        live =
            onBoard
                ++ (keep
                        |> List.filter (\key -> not (List.any (\( held, _ ) -> held == key) onBoard))
                        |> List.map (\key -> ( key, [] ))
                   )

        projects : List String
        projects =
            shownFirst (List.map Tuple.first layout)
                (unique (List.map .project sessions ++ List.map Tuple.first keep)
                    |> List.filter (\project -> List.any (\( ( held, _ ), _ ) -> held == project) live)
                )
    in
    List.map
        (\project ->
            ( project
            , lane (Maybe.withDefault [] (lookup project layout))
                (live
                    |> List.filter (\( ( held, _ ), _ ) -> held == project)
                    |> List.map (\( ( _, id ), cards ) -> ( id, cards ))
                )
            )
        )
        projects


{-| For every card id in the layout, the key of its group, which tells the group
apart from every other. A group keeps the key one of its cards had; one with
none takes its first card's id. Kept keys are given out first, and a key already
taken is lengthened until it is not. A new group also takes no key that was in
use before, so it is not mistaken for the group that had it.
-}
groupKeys : Dict String String -> Layout -> Dict String String
groupKeys previous layout =
    let
        cardIds : List (List String)
        cardIds =
            layout
                |> List.concatMap Tuple.second
                |> List.concatMap Tuple.second
                |> List.map Tuple.second

        had : List String -> Maybe String
        had ids =
            List.head (List.filterMap (\id -> Dict.get id previous) ids)

        kept : List ( String, List String )
        kept =
            List.filterMap (\ids -> Maybe.map (\key -> ( key, ids )) (had ids)) cardIds

        new : List ( String, List String )
        new =
            cardIds
                |> List.filter (\ids -> had ids == Nothing)
                |> List.filterMap (\ids -> Maybe.map (\first -> ( first, ids )) (List.head ids))
    in
    List.foldl giveKey ( Set.empty, Dict.empty ) kept
        |> Tuple.mapFirst (Set.union (Set.fromList (Dict.values previous)))
        |> (\given -> List.foldl giveKey given new)
        |> Tuple.second


giveKey : ( String, List String ) -> ( Set String, Dict String String ) -> ( Set String, Dict String String )
giveKey ( wanted, ids ) ( taken, keys ) =
    let
        key : String
        key =
            unused taken wanted
    in
    ( Set.insert key taken
    , List.foldl (\id -> Dict.insert id key) keys ids
    )


unused : Set String -> String -> String
unused taken key =
    if Set.member key taken then
        unused taken (key ++ "'")

    else
        key


lane : List ( String, List ( String, List String ) ) -> List ( String, List Board.Card ) -> List ( String, List ( String, List String ) )
lane stacks members =
    shownFirst (List.map Tuple.first stacks) (List.map Tuple.first members)
        |> List.filterMap
            (\id ->
                members
                    |> List.filter (\( member, _ ) -> member == id)
                    |> List.head
                    |> Maybe.map (\( _, cards ) -> ( id, groups (Maybe.withDefault [] (lookup id stacks)) cards ))
            )


{-| The shown groups without the cards that went, then the new cards: grouped
by source in order of first appearance, each group placed in turn against the
stack as it stands, joining the last group when that has its source and
otherwise opening a group at the end.
-}
groups : List ( String, List String ) -> List Board.Card -> List ( String, List String )
groups shown cards =
    let
        kept : List ( String, List String )
        kept =
            shown
                |> List.map (\( source, ids ) -> ( source, List.filter (\id -> List.any (\c -> c.id == id) cards) ids ))
                |> List.filter (\( _, ids ) -> not (List.isEmpty ids))

        placed : List String
        placed =
            List.concatMap Tuple.second kept
    in
    bySource (List.filter (\c -> not (List.member c.id placed)) cards)
        |> List.foldl place kept


place : ( String, List String ) -> List ( String, List String ) -> List ( String, List String )
place ( source, ids ) stack =
    case List.reverse stack of
        ( lastSource, lastIds ) :: before ->
            if lastSource == source then
                List.reverse (( source, lastIds ++ ids ) :: before)

            else
                stack ++ [ ( source, ids ) ]

        [] ->
            [ ( source, ids ) ]


bySource : List Board.Card -> List ( String, List String )
bySource cards =
    List.foldl
        (\c found ->
            if List.any (\( source, _ ) -> source == c.source) found then
                List.map
                    (\( source, ids ) ->
                        if source == c.source then
                            ( source, ids ++ [ c.id ] )

                        else
                            ( source, ids )
                    )
                    found

            else
                found ++ [ ( c.source, [ c.id ] ) ]
        )
        []
        cards


{-| The names already shown that are still present, then the new ones.
-}
shownFirst : List String -> List String -> List String
shownFirst shown present =
    let
        kept : List String
        kept =
            List.filter (\name -> List.member name present) shown
    in
    kept ++ List.filter (\name -> not (List.member name kept)) present


unique : List String -> List String
unique =
    List.foldl
        (\name found ->
            if List.member name found then
                found

            else
                found ++ [ name ]
        )
        []


lookup : String -> List ( String, a ) -> Maybe a
lookup key pairs =
    pairs
        |> List.filter (\( k, _ ) -> k == key)
        |> List.head
        |> Maybe.map Tuple.second
