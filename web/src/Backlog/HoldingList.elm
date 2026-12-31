module Backlog.HoldingList exposing (view)

{-| The list of what holds the backlog back, above the projects: the beads
others wait for, and why a project's could not be read. It words no rule of
why a bead holds another: it shows what docket sends.
-}

import Html exposing (Html, h2, li, p, section, span, text, ul)
import Html.Attributes exposing (attribute)
import Kit.RichView as RichView
import State.Snapshot.Backlog as Backlog


{-| The list, drawn from the backlog's projects and what docket sent as holding
them back; nothing when the backlog has no project or docket sent no list.
-}
view :
    { projects : List Backlog.Project
    , holding : Maybe (List Backlog.Entry)
    , onBead : String -> String -> msg
    , onBeadHover : String -> String -> RichView.Anchor -> msg
    , onBeadLeave : msg
    }
    -> Maybe (Html msg)
view config =
    if List.isEmpty config.projects then
        Nothing

    else
        Maybe.map (viewList config) config.holding


viewList :
    { a
        | projects : List Backlog.Project
        , onBead : String -> String -> msg
        , onBeadHover : String -> String -> RichView.Anchor -> msg
        , onBeadLeave : msg
    }
    -> List Backlog.Entry
    -> Html msg
viewList config entries =
    let
        errors : List String
        errors =
            List.filterMap (failure (List.length config.projects > 1)) config.projects

        ( state, content ) =
            if List.isEmpty entries && List.isEmpty errors then
                ( "empty", [ p [ attribute "data-part" "nothing" ] [ text "Nothing is holding the backlog back." ] ] )

            else
                ( "listed"
                , h2 [] [ text "Holding the backlog back" ]
                    :: List.map (\why -> p [ attribute "data-part" "failure" ] [ text why ]) errors
                    ++ viewEntries config entries
                )
    in
    section [ attribute "data-piece" "holding", attribute "data-state" state ] content


{-| Why a project's beads could not be read, in the project's own sentence.
-}
failure : Bool -> Backlog.Project -> Maybe String
failure named project =
    (case project.error of
        Just why ->
            Just why

        Nothing ->
            project.readyError
    )
        |> Maybe.map
            (\why ->
                if named then
                    project.name ++ ": " ++ why

                else
                    why
            )


viewEntries :
    { a
        | projects : List Backlog.Project
        , onBead : String -> String -> msg
        , onBeadHover : String -> String -> RichView.Anchor -> msg
        , onBeadLeave : msg
    }
    -> List Backlog.Entry
    -> List (Html msg)
viewEntries config entries =
    case entries of
        [] ->
            []

        first :: rest ->
            let
                named : Bool
                named =
                    List.any (\entry -> entry.project /= first.project) rest
            in
            [ ul [] (List.map (viewEntry config named) entries) ]


viewEntry :
    { a
        | projects : List Backlog.Project
        , onBead : String -> String -> msg
        , onBeadHover : String -> String -> RichView.Anchor -> msg
        , onBeadLeave : msg
    }
    -> Bool
    -> Backlog.Entry
    -> Html msg
viewEntry config named entry =
    let
        projectName : List (Html msg)
        projectName =
            if named then
                config.projects
                    |> List.filter (\project -> project.project == entry.project)
                    |> List.map (\project -> span [ attribute "data-part" "project" ] [ text ("· " ++ project.name) ])

            else
                []
    in
    li [ attribute "data-part" "entry" ]
        (span [ attribute "data-part" "id" ]
            [ RichView.beadLink
                { onBead = \id -> config.onBead id entry.project
                , onBeadHover = \id anchor -> config.onBeadHover id entry.project anchor
                , onBeadLeave = config.onBeadLeave
                }
                entry.id
                [ text entry.id ]
            ]
            :: span [ attribute "data-part" "title" ] [ text entry.title ]
            :: projectName
            ++ [ span [ attribute "data-part" "behind" ] [ text ("· " ++ String.fromInt (List.length entry.behind) ++ " behind") ] ]
        )
