from setuptools import setup
groups={'base':['core==2'], 'web':['http'], 'unused':['skip']}
deps=groups['base']
web=groups['base']+groups['web']
setup(install_requires=deps,extras_require={'web':web})
