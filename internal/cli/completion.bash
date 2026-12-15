# Load with source <(runs completion bash)
_runs() {
    local -a words=()
    local i word candidate quoted trim='' quote=''
    COMPREPLY=()
    for ((i=1; i<=COMP_CWORD; i++)); do
        word=${COMP_WORDS[i]}
        [[ $word == -- && $i -lt $COMP_CWORD ]] && return 0
        # A colon is a word break in Bash. Rejoin the ID for matching but
        # only replace the part to the right of the colon in Readline.
        if [[ $word == intellij && ${COMP_WORDS[i+1]} == : ]]; then
            ((i+=1))
            word+=:
            if ((i < COMP_CWORD)); then
                ((i+=1))
                word+=${COMP_WORDS[i]}
            fi
            if ((i == COMP_CWORD)); then trim=intellij:; fi
        fi
        # Never eval text supplied by a project or by the command line.
        quote=''
        case $word in
            \'*) quote="'"; word=${word#\'}; word=${word%\'} ;;
            \"*) quote='"'; word=${word#\"}; word=${word%\"} ;;
            *) word=${word//\\ / } ;;
        esac
        words+=("$word")
    done
    case ${COMP_WORDS[COMP_CWORD-1]} in
        --root|--java-home) compopt -o dirnames; return 0 ;;
    esac
    while IFS= read -r candidate; do
        candidate=${candidate#"$trim"}
        case $quote in
            "'") quoted=${candidate//\'/\'\\\'\'} ;;
            '"')
                quoted=${candidate//\\/\\\\}
                quoted=${quoted//\"/\\\"}
                quoted=${quoted//\$/\\\$}
                quoted=${quoted//\`/\\\`}
                quoted=${quoted//\!/\"\\\!\"}
                ;;
            *) printf -v quoted '%q' "$candidate" ;;
        esac
        COMPREPLY+=("$quoted")
    done < <(command runs __complete "${words[@]}")
}
complete -F _runs runs
