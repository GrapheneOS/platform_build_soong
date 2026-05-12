load("@builtin//path.star", "path")
load("@builtin//struct.star", "module")

def __filegroups(ctx, vars):
    return {}

__handlers = {}

def __step_config(ctx, vars, step_config):
    if vars.use_reclient:
        step_config["rules"].extend([
            {
                "name": "g.java.d8",
                "action": "g.java.d8RE",
                "timeout": "20m",
                "use_remote_exec_wrapper": True,
            },
            {
                "name": "g.java.javac",
                "action": "g.java.javacRE",
                "timeout": "20m",
                "use_remote_exec_wrapper": True,
            },
            {
                "name": "g.java.r8",
                "action": "g.java.r8RE",
                "timeout": "20m",
                "use_remote_exec_wrapper": True,
            },
        ])
        return step_config

    step_config["rules"].extend([
        {
            "name": "g.java.d8",
            "action": "g.java.d8",
            "remote": True,
            "platform_ref": "java16",
            "timeout": "20m",
            "deps": "none",  # disable remote: failed to get gcc deps: failed to normalize args: unsupported commandline.
        },
	{
            "name": "g.java.d8Inc",
            "action": "g.java.d8Inc",
            "remote": True,
            "platform_ref": "java16",
            "timeout": "20m",
        },
        {
            "name": "g.java.r8",
            "action": "g.java.r8",
            "remote": True,
            "platform_ref": "java16",
            "timeout": "20m",
            "deps": "none",  # disable remote: failed to get gcc deps: failed to normalize args: unsupported commandline.
        },
        {
            "name": "g.java.javac",
            "action": "g.java.javac",
            "remote": True,
            "platform_ref": "java16",
            "timeout": "20m",
        },
        {
            "name": "m.*.metalava",
            "action": "m.*.metalava",
            "remote": True,
            "platform_ref": "java16",
            "timeout": "20m",
        },
        {
            "name": "m.*.lint",
            "action": "m.*.lint",
            "remote": True,
            "platform_ref": "java16",
            "timeout": "20m",
        },
        {
            "name": "g.java.kotlinc",
            "action": "g.java.kotlinc",
            "remote": True,
            "platform_ref": "java16",
            "timeout": "20m",
        },
    ])
    return step_config

java = module(
    "java",
    step_config = __step_config,
    filegroups = __filegroups,
    handlers = __handlers,
)
